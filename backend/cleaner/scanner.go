package cleaner

import (
	"fmt"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"github.com/vitali-fedulov/images4"
	"goclean/config"
	"goclean/db"
	"goclean/imageReader"
	"goclean/log"
	"goclean/models"
	"goclean/previewer"
	"goclean/utils"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ScanProgress represents the current progress of a file system scan
type ScanProgress struct {
	Total         int64
	Processed     int64
	CurrentFile   string
	StartTime     time.Time
	EstimatedTime time.Duration
}

// Scanner handles file system scanning operations
type Scanner struct {
	rootDir        string
	logger         zerolog.Logger
	ignorePathList []string

	// Scan status tracking
	scanMutex    sync.Mutex
	isScanning   bool
	scanProgress ScanProgress

	// Notification mechanism
	scanCompleteCond *sync.Cond

	previewFolder string
}

// NewScanner creates a new Scanner instance
func NewScanner(rootDir string) *Scanner {
	s := &Scanner{
		rootDir:          rootDir,
		logger:           log.Logger,
		ignorePathList:   []string{},
		scanCompleteCond: sync.NewCond(&sync.Mutex{}),
		previewFolder:    path.Join(config.GocleanPath, config.PreviewFolderName),
	}

	// Ignore the program's own configuration directory
	gocleanAbsPath, err := filepath.Abs(config.GocleanPath)
	if err != nil {
		s.logger.Warn().Err(err).Msg("Failed to get absolute path of gocleanPath")
		gocleanAbsPath = config.GocleanPath // Fallback to relative path
	}
	s.logger.Info().Str("ignored_path", gocleanAbsPath).Msg("Will ignore gocleanPath directory")

	selfPath, err := os.Executable()
	if err != nil {
		s.logger.Warn().Err(err).Msg("Failed to get executable path")
	} else {
		selfPath, err = filepath.Abs(selfPath)
		if err != nil {
			s.logger.Warn().Err(err).Msg("Failed to get absolute path of executable")
		}
	}
	s.logger.Info().Str("ignored_path", selfPath).Msg("Will ignore selfPath")

	s.ignorePathList = append(s.ignorePathList, gocleanAbsPath, selfPath)

	go s.processPreviews()

	return s
}

func (s *Scanner) processPreviews() {
	dbInstance, err := db.GetDB()
	if err != nil {
		log.Logger.Error().Err(err).Msg("Failed to initialize database for preview processing")
		return
	}

	pviewer := previewer.NewFilePreviewer(s.previewFolder)
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		// 等待非扫描状态
		s.WaitForScanCompletion()

		// 分批读取 Preview 为空的数据
		const batchSize = 100
		var offset int
		for {
			file, err := dbInstance.FindFilesByQuery(db.Query{
				Preview: utils.StrPtr(""),
				Limit:   batchSize,
				Skip:    offset,
			})
			if err != nil {
				s.logger.Error().Err(err).Msg("Failed to query files with empty preview")
				break
			}
			if len(file) == 0 {
				break
			}

			// 处理当前批次
			for _, f := range file {
				if f.Preview != "" && utils.PathExists(path.Join(config.GocleanPath, config.PreviewFolderName, f.Preview)) {
					continue
				}

				// 生成预览
				preview, err := pviewer.GeneratePreview(f.Path)
				if err != nil {
					s.logger.Warn().Err(err).Str("path", f.Path).Msg("Failed to generate preview")
					continue
				}

				// 更新 PreviewPath 字段
				err = dbInstance.UpdateFileInfoField(f.ID, "Preview", preview)
				if err != nil {
					s.logger.Error().Err(err).Str("path", f.Path).Msg("Failed to update preview path")
				} else {
					s.logger.Debug().Str("path", f.Path).Str("preview", preview).Msg("Preview generated and saved")
				}
			}

			offset += batchSize
			s.logger.Debug().Int("processed_files", offset).Msg("Processed batch for previews")
		}
	}
}

// IsScanning returns true if a scan is in progress
func (s *Scanner) IsScanning() bool {
	s.scanMutex.Lock()
	defer s.scanMutex.Unlock()
	return s.isScanning
}

// GetScanProgress returns the current scan progress
func (s *Scanner) GetScanProgress() ScanProgress {
	s.scanMutex.Lock()
	defer s.scanMutex.Unlock()
	return s.scanProgress
}

// WaitForScanCompletion blocks until the current scan is complete
func (s *Scanner) WaitForScanCompletion() {
	s.scanCompleteCond.L.Lock()
	for s.IsScanning() {
		s.scanCompleteCond.Wait()
	}
	s.scanCompleteCond.L.Unlock()
}

func (s *Scanner) setScanStart(totalFiles int64) {
	s.scanMutex.Lock()
	defer s.scanMutex.Unlock()

	s.isScanning = true
	s.scanProgress = ScanProgress{
		StartTime: time.Now(),
		Total:     totalFiles + 1, // +1 for stats generation at the end
	}
	s.logger.Info().Str("root_dir", s.rootDir).Msg("Starting directory scan")
}

func (s *Scanner) setScanEnd() {
	s.scanMutex.Lock()
	s.isScanning = false
	s.scanMutex.Unlock()

	s.scanCompleteCond.L.Lock()
	s.scanCompleteCond.Broadcast() // Notify waiting goroutines
	s.scanCompleteCond.L.Unlock()

	s.logger.Info().Msg("Scan completed")
}

func (s *Scanner) updateScanProgress(currentPath string, processed int64) {
	s.scanMutex.Lock()
	s.scanProgress.CurrentFile = currentPath
	s.scanProgress.Processed = processed
	// Calculate estimated time remaining
	if processed > 0 {
		elapsed := time.Since(s.scanProgress.StartTime)
		perFile := elapsed / time.Duration(processed)
		remaining := perFile * time.Duration(s.scanProgress.Total-processed)
		s.scanProgress.EstimatedTime = remaining
	}
	s.scanMutex.Unlock()
	s.logger.Debug().
		Str("file", currentPath).
		Int64("processed", processed).
		Int64("total", s.scanProgress.Total).
		Msg("Processing file")
}

// Scan performs a full scan of the root directory
func (s *Scanner) Scan() error {
	// Check if scan is already running
	if s.IsScanning() {
		s.logger.Warn().Msg("Scan already in progress")
		return fmt.Errorf("scan already in progress")
	}

	// First phase: count files to establish progress baseline
	s.setScanStart(0)
	defer s.setScanEnd()
	totalFiles, err := utils.CountFiles(s.rootDir, s.ignorePathList)
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to count files")
	}
	s.logger.Info().Int64("total_files", totalFiles).Msg("Total files to process")

	// Second phase: begin actual scan
	s.setScanStart(totalFiles)

	// Initialize database
	dbInstance, err := db.GetDB()
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to initialize database")
		return fmt.Errorf("failed to initialize database: %v", err)
	}
	s.logger.Debug().Msg("Database initialized")

	// Load existing files for comparison
	var existingFiles []*models.FileInfo
	existingFiles, err = dbInstance.GetAllFileInfos()
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to retrieve existing files")
		return fmt.Errorf("failed to retrieve existing files: %v", err)
	}
	s.logger.Info().Int("existing_files", len(existingFiles)).Msg("Loaded existing files from database")

	// Create map for quick lookups
	existingFileSummaryMap := make(map[string]models.FileSummary)
	for _, file := range existingFiles {
		existingFileSummaryMap[file.Path] = models.FileSummary{
			ID:   file.ID,
			Path: file.Path,
			Hash: file.Hash,
		}
	}
	// Free memory
	existingFiles = nil

	// Track which files we've seen during this scan
	seenPaths := make(map[string]bool)
	processed := int64(0)

	var fileInfos []models.FileInfo
	err = filepath.WalkDir(s.rootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			s.logger.Error().Err(err).Str("path", path).Msg("Error during directory walk")
			return nil
		}

		absPath, err := filepath.Abs(path)
		if err != nil {
			s.logger.Warn().Err(err).Str("path", path).Msg("Failed to get absolute path")
			return nil
		}

		// Check if path should be ignored
		for _, ignorePath := range s.ignorePathList {
			if strings.HasPrefix(absPath, ignorePath) {
				if d.IsDir() {
					s.logger.Debug().Str("path", path).Msg("Skipping ignored directory")
					return filepath.SkipDir
				}
				return nil
			}
		}

		if d.IsDir() {
			return nil
		}

		// Mark this path as seen
		seenPaths[path] = true

		// Get file info
		info, err := d.Info()
		if err != nil {
			s.logger.Error().Err(err).Str("path", path).Msg("Failed to get file info")
			return nil
		}

		// Calculate file hash
		hash, err := utils.CalculateFileHash(path)
		if err != nil {
			s.logger.Warn().Err(err).Str("path", path).Msg("Failed to calculate file hash")
			hash = ""
		}

		// Check if file exists in database and hash is the same
		var fileInfo models.FileInfo
		existingFile, exists := existingFileSummaryMap[path]
		if exists {
			if hash == "" {
				fileInfo = CreateFileInfo(info, path, hash)
				fileInfo.ID = existingFile.ID
			} else {
				if existingFile.Hash != hash {
					fileInfo = CreateFileInfo(info, path, hash)
					fileInfo.ID = existingFile.ID
				} else {
					goto updateProgress
				}
			}
		} else {
			fileInfo = CreateFileInfo(info, path, hash)
			fileInfo.ID = uuid.New().String()
		}

		// Batch updates to optimize I/O
		fileInfos = append(fileInfos, fileInfo)
		if len(fileInfos) >= 100 {
			for i, fi := range fileInfos {
				err = dbInstance.SaveFileInfos([]*models.FileInfo{&fi})
				if err != nil {
					s.logger.Error().Err(err).Str("id", fi.ID).Str("path", fi.Path).Int("index", i).Msg("Failed to save file info")
				} else {
					s.logger.Debug().Str("id", fi.ID).Str("path", fi.Path).Msg("Successfully saved file info")
				}
			}
			s.logger.Debug().Int("batch_size", len(fileInfos)).Msg("Processed batch file infos")
			fileInfos = fileInfos[:0] // Clear slice, keep capacity
		}

	updateProgress:
		processed++
		s.updateScanProgress(path, processed)

		return nil
	})

	// Process any remaining file infos
	if len(fileInfos) > 0 {
		for i, fi := range fileInfos {
			err = dbInstance.SaveFileInfos([]*models.FileInfo{&fi})
			if err != nil {
				s.logger.Error().Err(err).Str("id", fi.ID).Str("path", fi.Path).Int("index", i).Msg("Failed to save file info")
			} else {
				s.logger.Debug().Str("id", fi.ID).Str("path", fi.Path).Msg("Successfully saved file info")
			}
		}
		s.logger.Debug().Int("batch_size", len(fileInfos)).Msg("Processed remaining file infos")
	}

	if err != nil {
		s.logger.Error().Err(err).Msg("Error during scan")
		return err
	}

	// Remove files that no longer exist
	var toDelete []string
	for epath, fileInfo := range existingFileSummaryMap {
		if !seenPaths[epath] {
			toDelete = append(toDelete, fileInfo.ID)
		}
	}
	for _, fileId := range toDelete {
		err = dbInstance.DeleteFileInfos([]string{fileId})
		if err != nil {
			s.logger.Error().Err(err).Str("fileId", fileId).Msg("Failed to delete file info")
		}
	}

	// Calculate statistics
	err = s.CalculateStatistics()
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to calculate file statistics")
		return fmt.Errorf("failed to calculate file statistics: %v", err)
	}

	processed++
	s.updateScanProgress("generated stat", processed)
	s.logger.Info().Int64("processed_files", processed).Msg("Scan finished")
	return nil
}

// CalculateStatistics calculates and saves various file statistics
func (s *Scanner) CalculateStatistics() error {
	s.logger.Info().Msg("Starting file statistics calculation")
	dbInstance, err := db.GetDB()
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to initialize database")
		return fmt.Errorf("failed to initialize database: %v", err)
	}

	// 使用流式查询代替一次性加载所有文件
	typeStats := make(map[string]struct {
		count int
		size  int64
	})
	totalFiles := 0
	totalSize := int64(0)

	// 分页查询，减少内存占用
	const batchSize = 1000
	var offset int
	for {
		isDelete := false
		batchFiles, err := dbInstance.FindFilesByQuery(db.Query{
			IsDelete: &isDelete,
			Limit:    batchSize,
			Skip:     offset,
		})
		if err != nil {
			s.logger.Error().Err(err).Msg("Failed to query files batch")
			return fmt.Errorf("failed to query files batch: %v", err)
		}
		if len(batchFiles) == 0 {
			break
		}

		// 处理当前批次
		for _, file := range batchFiles {
			typeStats[file.Type] = struct {
				count int
				size  int64
			}{
				count: typeStats[file.Type].count + 1,
				size:  typeStats[file.Type].size + file.Size,
			}
			totalFiles++
			totalSize += file.Size
		}

		offset += batchSize
		s.logger.Debug().Int("processed_files", offset).Msg("Processed batch for stats")
	}
	s.logger.Debug().Int("total_files", totalFiles).Msg("Retrieved files for stats")

	// 初始化 fileStats
	fileStats := make([]models.FileTypePieData, 0, len(typeStats))

	// 只有在有文件时才处理统计
	if totalFiles > 0 {
		// 转换为 FileTypePieData
		for ext, stats := range typeStats {
			percentage := (float64(stats.count) / float64(totalFiles)) * 100
			percentage = math.Round(percentage*10) / 10 // 保留 1 位小数
			fileStats = append(fileStats, models.FileTypePieData{
				Extension:   ext,
				Files:       stats.count,
				Percentage:  percentage,
				SizeInBytes: stats.size,
			})
		}

		// 按文件数量降序排序
		sort.Slice(fileStats, func(i, j int) bool {
			return fileStats[i].Files > fileStats[j].Files
		})
	}

	// 创建统计结果
	result := models.FileDistribution{
		Files:           totalFiles,
		SizeInBytes:     totalSize,
		FileTypePieData: fileStats,
	}

	// 更新 SystemInfo
	systemInfo := models.SystemInfo{
		ID:           config.SystemInfoId,
		LastScanTime: time.Now(),
		FileStat:     result,
	}

	err = dbInstance.SaveSystemInfo(&systemInfo)
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to save system info")
		return fmt.Errorf("failed to save system info: %v", err)
	}

	s.logger.Info().
		Int("total_files", result.Files).
		Int64("total_size", result.SizeInBytes).
		Msg("Completed file statistics")
	return nil
}

func CreateFileInfo(fileInfo fs.FileInfo, path string, hash string) models.FileInfo {
	// File is new or changed, proceed with processing
	fileType := utils.GetFileType(path)
	log.Logger.Debug().Str("path", path).Str("type", fileType).Msg("Determined file type")

	// Calculate icon if it's an image
	var icon images4.IconT
	img, err := imageReader.OpenImage(path)
	if err == nil {
		icon = images4.Icon(img)
		img = nil
		log.Logger.Debug().Str("path", path).Msg("Generated image icon")
	}

	// Create or update FileInfo model
	return models.FileInfo{
		Name:     fileInfo.Name(),
		Path:     path,
		ModTime:  fileInfo.ModTime(),
		Size:     fileInfo.Size(),
		Type:     fileType,
		Hash:     hash,
		Icon:     icon,
		Preview:  "",
		IsDelete: false,
	}
}
