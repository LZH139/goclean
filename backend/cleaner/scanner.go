package cleaner

import (
	"fmt"
	"github.com/bits-and-blooms/bloom/v3"
	art "github.com/plar/go-adaptive-radix-tree/v2"
	"github.com/rs/zerolog"
	"goclean/config"
	"goclean/db"
	"goclean/log"
	"goclean/models"
	"goclean/previewer"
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
	Type utils.FileType
	Info fs.FileInfo
}

// FileResult represents the result of processing a file
type FileResult struct {
	FileInfo *models.FileInfo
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

	previewer *previewer.FilePreviewer

	idGenerator *utils.IDGenerator

	// 并发扫描参数
	workerCount int

	db *db.DB

	largeImageSem *sync.Mutex

	// 路径树
	pathTree *utils.SafeART

	// 布隆过滤器
	bloomFilter *bloom.BloomFilter
}

// NewScanner creates a new Scanner instance
func NewScanner(rootDir string) *Scanner {
	logger := log.Logger

	boltdb := db.GetDB()

	s := &Scanner{
		rootDir:          rootDir,
		logger:           logger,
		ignorePathList:   []string{},
		scanCompleteCond: sync.NewCond(&sync.Mutex{}),
		previewer:        previewer.NewFilePreviewer(path.Join(config.GocleanPath, config.PreviewFolderName)),
		workerCount:      runtime.NumCPU(),
		largeImageSem:    &sync.Mutex{},
		db:               boltdb,
		idGenerator:      utils.NewIDGenerator(),
		pathTree:         utils.NewSafeART(),
		bloomFilter:      nil,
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

// buildPathRadixTree builds a radix tree with file paths for quick lookup
func (s *Scanner) buildPathRadixTree() error {
	s.logger.Info().Msg("Building path radix tree from database...")
	start := time.Now()

	count := 0
	maxId := uint32(0)
	err := s.db.IterateFiles(func(files []models.FileInfo) error {
		for _, file := range files {
			key := art.Key(file.Path)

			value := utils.IDCompact{}
			value.Set(file.ID, file.ModTime)

			s.pathTree.Insert(key, value)

			count++
			if file.ID > maxId {
				maxId = file.ID
			}
		}
		return nil
	})

	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to build path radix tree")
		return fmt.Errorf("failed to build path radix tree: %v", err)
	}

	// 设置下一个id位置
	s.idGenerator.Reset(maxId + 1)

	elapsed := time.Since(start)
	s.logger.Info().Uint32("next_id", maxId+1).Int("file_count", count).Dur("elapsed", elapsed).Msg("Path radix tree built successfully")
	return nil
}

// Scan performs a full scan of the root directory
func (s *Scanner) Scan() error {
	// Check if scan is already running
	if s.IsScanning() {
		s.logger.Warn().Msg("Scan already in progress")
		return fmt.Errorf("scan already in progress")
	}

	// Clear existing tree if any
	s.pathTree.Reset()

	// 1. 计算文件总数
	s.setScanStart(0)
	defer s.setScanEnd()
	totalFiles, err := utils.CountFiles(s.rootDir, s.ignorePathList)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to count files")
		return fmt.Errorf("failed to count files")
	}
	s.logger.Info().Int64("total_files", totalFiles).Msg("Total files to process")
	s.updateScanProgress("file counting ended")

	// 1.1 构建查重目录树
	err = s.buildPathRadixTree()
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to build path radix tree")
		return fmt.Errorf("failed to build path radix tree")
	}

	// 2. begin actual scan
	s.setScanStart(totalFiles)

	// Track which files we've seen during this scan
	s.bloomFilter = bloom.NewWithEstimates(uint(totalFiles), 0.01)

	taskChan := make(chan FileTask, 10)     // 任务管道，容量 10
	resultChan := make(chan FileResult, 10) // 结果管道，容量 100
	var scanWg sync.WaitGroup               // 用于等待主扫描 goroutine
	var workerWg sync.WaitGroup             // 用于等待工作 goroutine
	var collectWg sync.WaitGroup            // 用于等待收集 goroutine

	scanWg.Add(1)
	go s.assignTasks(taskChan, &scanWg)

	// 启动工作 goroutine
	for i := 1; i < s.workerCount; i++ {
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

	// 建立索引
	err = s.db.BuildAllIndexes()
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to build all indexes")
		return fmt.Errorf("failed to build all indexes: %v", err)
	}

	// Remove files that no longer exist
	err = s.removeNonExistentFiles()
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to remove non-existent files")
	}

	// Calculate statistics
	err = s.CalculateStatistics()
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to calculate file statistics")
		return fmt.Errorf("failed to calculate file statistics: %v", err)
	}

	s.bloomFilter = nil
	s.pathTree.Reset()
	runtime.GC()

	s.updateScanProgress("generated stat")
	s.logger.Info().Msg("Scan finished")
	return nil
}

func (s *Scanner) assignTasks(taskChan chan<- FileTask, wg *sync.WaitGroup) {
	defer wg.Done()

	s.logger.Info().Msg("Main scan goroutine started")
	err := filepath.WalkDir(s.rootDir, func(path string, d fs.DirEntry, err error) error {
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
		s.bloomFilter.AddString(path)

		// Get file info
		info, err := d.Info()
		if err != nil {
			s.logger.Error().Err(err).Str("path", path).Msg("Failed to get file info")
			return nil
		}
		fileType := utils.GetFileType(path)
		taskChan <- FileTask{Path: path, Type: fileType, Info: info}

		return nil
	})
	if err != nil {
		s.logger.Error().Err(err).Msg("Error during scan")
	}
	s.logger.Info().Msg("Main scan goroutine completed")
}

// 新增：工作 goroutine 处理函数，负责处理单个文件
func (s *Scanner) worker(id int, taskChan <-chan FileTask, resultChan chan<- FileResult, wg *sync.WaitGroup) {
	defer wg.Done()
	s.logger.Info().Int("worker_id", id).Msg("Worker goroutine started")

	for task := range taskChan {
		fPath := task.Path
		fInfo := task.Info
		fType := task.Type

		s.updateScanProgress(fPath)

		var fileInfo *models.FileInfo
		value, found := s.pathTree.Search(art.Key(fPath))
		if found {
			fOldInfo := value.(utils.IDCompact)
			if fInfo.ModTime().Unix() == fOldInfo.GetModTime() {
				s.logger.Debug().Int("worker_id", id).Str("fPath", fPath).Msg("File unchanged (by modtime), skipping")
				continue
			}

			// Calculate file hash
			hash, err := utils.CalculateFileHash(fPath)
			if err != nil {
				s.logger.Error().Err(err).Str("fPath", fPath).Msg("Failed to calculate file hash")
				hash = 0
			}

			// File exists but hash changed or hash is empty, update
			fileInfo = s.createFileInfo(fInfo, fPath, hash, fType)
			fileInfo.ID = fOldInfo.GetID()
		} else {

			// Calculate file hash
			hash, err := utils.CalculateFileHash(fPath)
			if err != nil {
				s.logger.Error().Err(err).Str("fPath", fPath).Msg("Failed to calculate file hash")
				hash = 0
			}

			// File exists but hash changed or hash is empty, update
			fileInfo = s.createFileInfo(fInfo, fPath, hash, fType)
			fileInfo.ID, _ = s.idGenerator.NextID()

		}

		// Send result to result channel
		resultChan <- FileResult{FileInfo: fileInfo, Error: nil}
		s.logger.Debug().Int("worker_id", id).Str("fPath", fPath).Msg("Processed file")
	}
}

// 新增：收集 goroutine 处理函数，负责批量保存文件信息
func (s *Scanner) collectResults(resultChan <-chan FileResult, wg *sync.WaitGroup) {
	defer wg.Done()
	s.logger.Info().Msg("Collector goroutine started")

	const batchSize = 5000 // 减少 batchSize，降低单次内存分配
	fileInfos := make([]*models.FileInfo, 0, batchSize)
	for result := range resultChan {
		fileInfos = append(fileInfos, result.FileInfo)
		if len(fileInfos) >= batchSize {

			err := s.db.InsertFiles(fileInfos)
			if err != nil {
				s.logger.Error().Err(err).Int("batch_size", len(fileInfos)).Msg("Failed to save file info batch")
			} else {
				s.logger.Debug().Int("batch_size", len(fileInfos)).Msg("Successfully saved file info batch")
			}
			fileInfos = fileInfos[:0]
			runtime.GC()
		}
	}

	if len(fileInfos) > 0 {
		err := s.db.InsertFiles(fileInfos)
		if err != nil {
			s.logger.Error().Err(err).Int("batch_size", len(fileInfos)).Msg("Failed to save remaining file info batch")
		} else {
			s.logger.Debug().Int("batch_size", len(fileInfos)).Msg("Successfully saved remaining file info batch")
		}
	}

	s.logger.Info().Msg("Collector goroutine completed")
}

func (s *Scanner) removeNonExistentFiles() error {
	s.logger.Info().Msg("Starting to remove non-existent file records")
	defer func() {
		s.bloomFilter.ClearAll() // 清空位数组
		s.bloomFilter = nil      // 显式释放
		runtime.GC()             // 强制触发 GC
	}()

	var toDelete []uint32
	err := s.db.IterateFiles(func(files []models.FileInfo) error {
		for _, file := range files {
			if !s.bloomFilter.TestString(file.Path) && !file.IsDelete {
				toDelete = append(toDelete, file.ID)
			}
		}
		return nil
	})
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to iterate files for deletion check")
		return fmt.Errorf("failed to iterate files: %v", err)
	}

	if len(toDelete) > 0 {
		err = s.db.DeleteFileInfos(toDelete)
		if err != nil {
			s.logger.Error().Err(err).Int("files_to_delete", len(toDelete)).Msg("Failed to delete file infos")
			return fmt.Errorf("failed to delete file infos: %v", err)
		}
		s.logger.Info().Int("deleted_files", len(toDelete)).Msg("Successfully deleted non-existent file records")
	} else {
		s.logger.Info().Msg("No non-existent file records found to delete")
	}

	return nil
}

// CalculateStatistics calculates and saves various file statistics
func (s *Scanner) CalculateStatistics() error {
	s.logger.Info().Msg("Starting file statistics calculation")
	// 使用流式查询代替一次性加载所有文件
	typeStats := make(map[string]struct {
		count int
		size  int64
	})
	totalFiles := 0
	totalSize := int64(0)

	// 使用 IterateFiles 分批处理
	err := s.db.IterateFiles(func(batchFiles []models.FileInfo) error {
		for _, file := range batchFiles {
			if file.IsDelete {
				continue // 跳过已标记为删除的文件
			}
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
		return nil
	})
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to iterate files for statistics")
		return fmt.Errorf("failed to iterate files: %v", err)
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

	err = s.db.SaveSystemInfo(&systemInfo)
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

func (s *Scanner) createFileInfo(fileInfo fs.FileInfo, path string, hash uint64, fileType utils.FileType) *models.FileInfo {

	defer runtime.GC()

	fileInfoModel := models.FileInfo{
		Name:    fileInfo.Name(),
		Path:    path,
		ModTime: fileInfo.ModTime().Unix(),
		Size:    fileInfo.Size(),
		Type:    fileType.String(),
		Hash:    hash,
		Icon:    0,
		Preview: models.Preview{
			Type: "",
			Data: nil,
		},
		IsDelete: false,
	}

	if fileType.IsImage() {
		pixelCount, err := utils.GetImagePixel(path)
		if err != nil {
			s.logger.Error().Err(err).Msgf("Failed to get pixel for %s", path)
		}

		if fileInfo.Size() >= config.MaxPicThreshold || pixelCount >= config.MaxPixelCount {
			return &fileInfoModel
		}

		needsLock := fileInfo.Size() > config.LargePicThreshold || pixelCount > config.LargePixelCount

		// 加锁处理大图
		if needsLock {
			s.largeImageSem.Lock()
			defer s.largeImageSem.Unlock()
		}

		imageHash, previewData, err := utils.GetImageHash(path)
		if err != nil {
			s.logger.Error().Err(err).Msgf("Failed to generate image preview for %s", path)
			return &fileInfoModel
		}

		fileInfoModel.Preview = models.Preview{
			Data: previewData,
			Type: "image",
		}
		_ = fileInfoModel.Preview.Compress()
		fileInfoModel.Icon = imageHash

	} else {
		p, err := s.previewer.GeneratePreview(path)
		if err != nil {
			s.logger.Error().
				Str("error", fmt.Sprintf("%.100s", err.Error())).
				Msg(fmt.Sprintf("%s Failed to generate preview: %.50s", path, err.Error()))

		}
		_ = p.Compress()
		fileInfoModel.Preview = p

	}

	return &fileInfoModel
}
