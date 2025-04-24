package cleaner

import (
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"github.com/vitali-fedulov/images4"
	"goclean/config"
	"goclean/db"
	"goclean/imageReader"
	"goclean/log"
	"goclean/models"
	"goclean/utils"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// FileTask represents a file to be processed by a worker
type FileTask struct {
	Path string
	Info fs.FileInfo
}

// FileResult represents the result of processing a file
type FileResult struct {
	FileInfo models.FileInfo
	Error    error
}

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

	// 并发扫描参数
	workerCount      int
	existingFilesMap sync.Map
}

// NewScanner creates a new Scanner instance
func NewScanner(rootDir string) *Scanner {
	s := &Scanner{
		rootDir:          rootDir,
		logger:           log.Logger,
		ignorePathList:   []string{},
		scanCompleteCond: sync.NewCond(&sync.Mutex{}),
		previewFolder:    path.Join(config.GocleanPath, config.PreviewFolderName),
		workerCount:      runtime.NumCPU() / 2,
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

	return s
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
		Total:     totalFiles + 2, // +1 for stats generation at the end， +1 for the phrase 1
		Processed: 0,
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

func (s *Scanner) updateScanProgress(currentPath string) {
	s.scanMutex.Lock()
	s.scanProgress.CurrentFile = currentPath
	s.scanProgress.Processed = s.scanProgress.Processed + 1
	// Calculate estimated time remaining
	if s.scanProgress.Processed > 0 {
		elapsed := time.Since(s.scanProgress.StartTime)
		perFile := elapsed / time.Duration(s.scanProgress.Processed)
		remaining := perFile * time.Duration(s.scanProgress.Total-s.scanProgress.Processed)
		s.scanProgress.EstimatedTime = remaining
	}
	s.scanMutex.Unlock()
	s.logger.Debug().
		Str("file", currentPath).
		Int64("processed", s.scanProgress.Processed).
		Int64("total", s.scanProgress.Total).
		Msg("Processing file")
}

func (s *Scanner) loadExistingFiles() {
	boltdb, err := db.GetDB()
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to initialize database")
		return
	}

	const batchSize = 1000 // 增加批量大小以减少查询次数
	var offset int
	for {
		batchFiles, err := boltdb.FindFilesByQuery(db.Query{
			IsDelete: new(bool),
			Limit:    batchSize,
			Skip:     offset,
		})
		if err != nil {
			s.logger.Error().Err(err).Msg("Failed to retrieve existing files batch")
			return
		}
		if len(batchFiles) == 0 {
			break
		}

		// 批量加载到 sync.Map，减少锁竞争
		for _, file := range batchFiles {
			s.existingFilesMap.Store(file.Path, models.FileSummary{
				ID:   file.ID,
				Path: file.Path,
				Hash: file.Hash,
			})
		}

		offset += len(batchFiles) // 使用实际返回的批次大小
		s.logger.Debug().Int("processed_files", offset).Msg("Processed batch for existing files")
	}

	s.logger.Info().Int("total_files", offset).Msg("Loaded existing files from database")
}

// Scan performs a full scan of the root directory
func (s *Scanner) Scan() error {
	// Check if scan is already running
	if s.IsScanning() {
		s.logger.Warn().Msg("Scan already in progress")
		return fmt.Errorf("scan already in progress")
	}

	// 1. count files to establish progress baseline
	s.setScanStart(0)
	defer s.setScanEnd()
	totalFiles, err := utils.CountFiles(s.rootDir, s.ignorePathList)
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to count files")
	}
	s.logger.Info().Int64("total_files", totalFiles).Msg("Total files to process")
	s.updateScanProgress("file counting ended")

	// 2. begin actual scan
	s.setScanStart(totalFiles)

	// Load existing files for comparison
	s.loadExistingFiles()

	// Initialize database
	boltdb, err := db.GetDB()
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to initialize database")
		return fmt.Errorf("failed to initialize database: %v", err)
	}
	s.logger.Debug().Msg("Database initialized")

	// Track which files we've seen during this scan
	seenPaths := make(map[string]bool, totalFiles)
	taskChan := make(chan FileTask, 10)     // 任务管道，容量 1000
	resultChan := make(chan FileResult, 10) // 结果管道，容量 1000
	var scanWg sync.WaitGroup               // 用于等待主扫描 goroutine
	var workerWg sync.WaitGroup             // 用于等待工作 goroutine
	var collectWg sync.WaitGroup            // 用于等待收集 goroutine

	scanWg.Add(1)
	go func() {
		defer scanWg.Done()
		s.logger.Info().Msg("Main scan goroutine started")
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

			// Send task to workers
			taskChan <- FileTask{Path: path, Info: info}
			return nil
		})
		if err != nil {
			s.logger.Error().Err(err).Msg("Error during scan")
		}
		s.logger.Info().Msg("Main scan goroutine completed")
	}()

	// 启动工作 goroutine
	for i := 0; i < s.workerCount; i++ {
		workerWg.Add(1)
		go s.worker(i, taskChan, resultChan, &workerWg)
	}

	// 启动收集 goroutine
	collectWg.Add(1)
	go s.collectResults(resultChan, &collectWg)

	// 等待主扫描完成并关闭任务管道
	scanWg.Wait()
	close(taskChan)

	// 等待所有工作 goroutine 完成并关闭结果管道
	workerWg.Wait()
	close(resultChan)

	// 等待收集 goroutine 完成
	collectWg.Wait()

	// Remove files that no longer exist
	var toDelete []string
	s.existingFilesMap.Range(func(epath, value interface{}) bool {
		pathStr, ok1 := epath.(string)
		fileInfo, ok2 := value.(models.FileSummary) // 用你实际的类型替换 YourFileInfoType

		if !ok1 || !ok2 {
			// 类型断言失败，跳过该项
			return true
		}

		if !seenPaths[pathStr] {
			toDelete = append(toDelete, fileInfo.ID)
		}

		return true
	})

	for _, fileId := range toDelete {
		err = boltdb.DeleteFileInfos([]string{fileId})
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

	s.updateScanProgress("generated stat")
	s.logger.Info().Msg("Scan finished")
	return nil
}

// 新增：工作 goroutine 处理函数，负责处理单个文件
func (s *Scanner) worker(id int, taskChan <-chan FileTask, resultChan chan<- FileResult, wg *sync.WaitGroup) {
	defer wg.Done()
	s.logger.Info().Int("worker_id", id).Msg("Worker goroutine started")

	for task := range taskChan {
		taskPath := task.Path
		taskInfo := task.Info

		// Calculate file hash
		hash, err := utils.CalculateFileHash(taskPath)
		if err != nil {
			s.logger.Warn().Err(err).Str("taskPath", taskPath).Msg("Failed to calculate file hash")
			hash = ""
		}

		// Check if file exists in database and hash is the same
		var fileInfo models.FileInfo

		if v, ok := s.existingFilesMap.Load(taskPath); ok {
			if fileSum, ok := v.(models.FileSummary); ok {
				if hash != "" {
					// 存在但不一样也创建
					if fileSum.Hash != hash {
						fileInfo = s.createFileInfo(taskInfo, taskPath, hash)
						fileInfo.ID = fileSum.ID
					} else {
						// 存在且一样则忽略
						s.logger.Debug().Int("worker_id", id).Str("taskPath", taskPath).Msg("File unchanged, skipping")
						continue
					}
				} else {
					// 存在但为空也创建
					fileInfo = s.createFileInfo(taskInfo, taskPath, hash)
					fileInfo.ID = fileSum.ID
				}
			} else {
				resultChan <- FileResult{FileInfo: fileInfo, Error: errors.New(fmt.Sprintf("type assertion for %s failed", fileInfo.ID))}
			}
		} else {
			// 不存在则创建
			fileInfo = s.createFileInfo(taskInfo, taskPath, hash)
			fileInfo.ID = uuid.New().String()
		}

		// Send result to result channel
		resultChan <- FileResult{FileInfo: fileInfo, Error: nil}
		s.logger.Debug().Int("worker_id", id).Str("taskPath", taskPath).Msg("Processed file")
	}
}

// 新增：收集 goroutine 处理函数，负责批量保存文件信息
func (s *Scanner) collectResults(resultChan <-chan FileResult, wg *sync.WaitGroup) {
	defer wg.Done()
	s.logger.Info().Msg("Collector goroutine started")

	boltdb, err := db.GetDB()
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to initialize database")
		return
	}

	const batchSize = 100
	fileInfos := make([]models.FileInfo, 0, batchSize) // 预分配容量
	for result := range resultChan {
		s.updateScanProgress(result.FileInfo.Path)

		if result.Error != nil {
			s.logger.Error().Err(result.Error).Str("path", result.FileInfo.Path).Msg("Error in file result")
			continue
		}

		fileInfos = append(fileInfos, result.FileInfo)
		if len(fileInfos) >= batchSize {
			err := boltdb.SaveFileInfos(toFileInfoPtrs(fileInfos))
			if err != nil {
				s.logger.Error().Err(err).Int("batch_size", len(fileInfos)).Msg("Failed to save file info batch")
			} else {
				s.logger.Debug().Int("batch_size", len(fileInfos)).Msg("Successfully saved file info batch")
			}
			fileInfos = fileInfos[:0] // 清空切片，保留容量
		}
	}

	if len(fileInfos) > 0 {
		err := boltdb.SaveFileInfos(toFileInfoPtrs(fileInfos))
		if err != nil {
			s.logger.Error().Err(err).Int("batch_size", len(fileInfos)).Msg("Failed to save remaining file info batch")
		} else {
			s.logger.Debug().Int("batch_size", len(fileInfos)).Msg("Successfully saved remaining file info batch")
		}
	}

	s.logger.Info().Msg("Collector goroutine completed")
}

func toFileInfoPtrs(fileInfos []models.FileInfo) []*models.FileInfo {
	ptrs := make([]*models.FileInfo, len(fileInfos))
	for i, v := range fileInfos {
		ptrs[i] = &v
	}
	return ptrs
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

func (s *Scanner) createFileInfo(fileInfo fs.FileInfo, path string, hash string) models.FileInfo {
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

	//pviewer := previewer.NewFilePreviewer(s.previewFolder)
	//preview, _ := pviewer.GeneratePreview(path)

	// Create or update FileInfo model
	return models.FileInfo{
		Name:     fileInfo.Name(),
		Path:     path,
		ModTime:  fileInfo.ModTime(),
		Size:     fileInfo.Size(),
		Type:     fileType,
		Hash:     hash,
		Icon:     icon,
		Preview:  models.Preview{},
		IsDelete: false,
	}
}
