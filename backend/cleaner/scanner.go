package cleaner

import (
	"fmt"
	"github.com/bits-and-blooms/bloom/v3"
	art "github.com/plar/go-adaptive-radix-tree/v2"
	"github.com/rs/zerolog"
	"goclean/config"
	db "goclean/db3"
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
	Path     string
	Type     utils.FileType
	Info     fs.FileInfo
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
	scanMutex      sync.Mutex
	isScanning     bool
	scanProgress   ScanProgress
	previewer      *previewer.FilePreviewer
	idGenerator    *utils.IDGenerator
	workerCount    int
	db             *db.DB
	largeImageSem  *sync.Mutex
	pathTree       *utils.SafeART
	bloomFilter    *bloom.BloomFilter
	timeTracker    *TimeTracker
}

// NewScanner creates a new Scanner instance
func NewScanner(rootDir string) *Scanner {
	logger := log.Logger
	boltdb := db.GetDB()

	s := &Scanner{
		rootDir:        rootDir,
		logger:         logger,
		ignorePathList: []string{},
		previewer:      previewer.NewFilePreviewer(path.Join(config.GocleanPath, config.PreviewFolderName)),
		workerCount:    runtime.NumCPU(),
		largeImageSem:  &sync.Mutex{},
		db:             boltdb,
		idGenerator:    utils.NewIDGenerator(),
		pathTree:       utils.NewSafeART(),
		bloomFilter:    nil,
		timeTracker:    NewTimeTracker(config.EnableTimeTracking), // Enable time tracking; set to false in production
	}

	gocleanAbsPath, err := filepath.Abs(config.GocleanPath)
	if err != nil {
		s.logger.Warn().Err(err).Msg("Failed to get absolute path of gocleanPath")
		gocleanAbsPath = config.GocleanPath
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

func (s *Scanner) setScanStart(totalFiles int64) {
	s.scanMutex.Lock()
	defer s.scanMutex.Unlock()

	s.isScanning = true
	s.scanProgress = ScanProgress{
		StartTime: time.Now(),
		Total:     totalFiles + 2,
		Processed: 0,
	}
	s.logger.Info().Str("root_dir", s.rootDir).Msg("Starting directory scan")
}

func (s *Scanner) setScanEnd() {
	s.scanMutex.Lock()
	s.isScanning = false
	s.scanMutex.Unlock()

	s.logger.Info().Msg("Scan completed")
}

func (s *Scanner) updateScanProgress(currentPath string) {
	s.scanMutex.Lock()
	s.scanProgress.CurrentFile = currentPath
	s.scanProgress.Processed = s.scanProgress.Processed + 1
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

	s.idGenerator.Reset(maxId + 1)
	s.logger.Info().Uint32("next_id", maxId+1).Int("file_count", count).Msg("Path radix tree built successfully")
	return nil
}

// Scan performs a full scan of the root directory
func (s *Scanner) Scan() error {
	if s.IsScanning() {
		s.logger.Warn().Msg("Scan already in progress")
		return fmt.Errorf("scan already in progress")
	}

	s.pathTree.Reset()
	s.timeTracker.StartTotal()
	defer s.timeTracker.PrintSummary()
	defer s.timeTracker.EndTotal()

	s.setScanStart(0)
	defer s.setScanEnd()

	s.timeTracker.StartStep("Count Files")
	totalFiles, err := utils.CountFiles(s.rootDir, s.ignorePathList)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to count files")
		return fmt.Errorf("failed to count files")
	}
	s.logger.Info().Int64("total_files", totalFiles).Msg("Total files to process")
	s.updateScanProgress("file counting ended")
	s.timeTracker.EndStep("Count Files")

	s.timeTracker.StartStep("Build Path Radix Tree")
	err = s.buildPathRadixTree()
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to build path radix tree")
		return fmt.Errorf("failed to build path radix tree")
	}
	s.timeTracker.EndStep("Build Path Radix Tree")

	s.setScanStart(totalFiles)
	s.bloomFilter = bloom.NewWithEstimates(uint(totalFiles), 0.01)

	taskChan := make(chan FileTask, 10)
	resultChan := make(chan FileTask, 10)
	var scanWg sync.WaitGroup
	var workerWg sync.WaitGroup
	var collectWg sync.WaitGroup

	s.timeTracker.StartStep("Process Files")
	scanWg.Add(1)
	go s.assignTasks(taskChan, &scanWg)

	for i := 1; i < s.workerCount; i++ {
		workerWg.Add(1)
		go s.worker(i, taskChan, resultChan, &workerWg)
	}

	collectWg.Add(1)
	go s.collectResults(resultChan, &collectWg)

	scanWg.Wait()
	close(taskChan)
	fmt.Println(1)

	workerWg.Wait()
	close(resultChan)
	fmt.Println(2)

	collectWg.Wait()
	s.timeTracker.EndStep("Process Files")
	fmt.Println(3)

	s.timeTracker.StartStep("Build Indexes")
	err = s.db.BuildAllIndexes()
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to build all indexes")
		return fmt.Errorf("failed to build all indexes: %v", err)
	}
	s.timeTracker.EndStep("Build Indexes")

	fmt.Println(4)

	s.timeTracker.StartStep("Clean and Calculate Stats")
	err = s.CleanAndCalculateStats()
	if err != nil {
		s.logger.Error().Err(err).Msg("Failed to clean non-existent files and calculate statistics")
		return fmt.Errorf("failed to clean non-existent files and calculate statistics: %v", err)
	}
	s.timeTracker.EndStep("Clean and Calculate Stats")

	fmt.Println(5)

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

		s.bloomFilter.AddString(path)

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

// worker processes file tasks and sends results to the result channel
func (s *Scanner) worker(id int, taskChan <-chan FileTask, resultChan chan<- FileTask, wg *sync.WaitGroup) {
	defer wg.Done()
	s.logger.Info().Int("worker_id", id).Msg("Worker goroutine started")

	for task := range taskChan {
		fPath := task.Path
		fInfo := task.Info
		fType := task.Type

		s.updateScanProgress(fPath)

		var fileInfo *models.FileInfo
		s.timeTracker.TrackFile(fPath, func() {
			value, found := s.pathTree.Search(art.Key(fPath))
			if found {
				fOldInfo := value.(utils.IDCompact)
				if fInfo.ModTime().Unix() == fOldInfo.GetModTime() {
					s.logger.Debug().Int("worker_id", id).Str("fPath", fPath).Msg("File unchanged (by modtime), skipping")
					return
				}

				var hash uint64
				s.timeTracker.TrackFunction("CalculateFileHash", fPath, func() {
					var err error
					hash, err = utils.FastCalculateFileHash(fPath)
					if err != nil {
						s.logger.Error().Err(err).Str("fPath", fPath).Msg("Failed to calculate file hash")
						hash = 0
					}
				})

				fileInfo = s.createFileInfo(fInfo, fPath, hash, fType)
				fileInfo.ID = fOldInfo.GetID()
			} else {
				var hash uint64
				s.timeTracker.TrackFunction("CalculateFileHash", fPath, func() {
					var err error
					hash, err = utils.FastCalculateFileHash(fPath)
					if err != nil {
						s.logger.Error().Err(err).Str("fPath", fPath).Msg("Failed to calculate file hash")
						hash = 0
					}
				})

				fileInfo = s.createFileInfo(fInfo, fPath, hash, fType)
				fileInfo.ID, _ = s.idGenerator.NextID()
			}

			task.FileInfo = fileInfo
			task.Error = nil
			resultChan <- task
			s.logger.Debug().Int("worker_id", id).Str("fPath", fPath).Msg("Processed file")
		})
	}
}

func (s *Scanner) collectResults(resultChan <-chan FileTask, wg *sync.WaitGroup) {
	defer wg.Done()
	s.logger.Info().Msg("Collector goroutine started")

	const batchSize = 5000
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

func (s *Scanner) CleanAndCalculateStats() error {
	s.logger.Info().Msg("Starting to clean non-existent files and calculate statistics")
	defer func() {
		s.bloomFilter.ClearAll()
		s.bloomFilter = nil
		runtime.GC()
	}()

	var toDelete []uint32
	typeStats := make(map[string]struct {
		count int
		size  int64
	})
	totalFiles := 0
	totalSize := int64(0)

	err := s.db.IterateFiles(func(batchFiles []models.FileInfo) error {
		for _, file := range batchFiles {
			if !s.bloomFilter.TestString(file.Path) && !file.IsDelete {
				toDelete = append(toDelete, file.ID)
			}

			if file.IsDelete {
				continue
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
		s.logger.Error().Err(err).Msg("Failed to iterate files for cleaning and statistics")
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

	fileStats := make([]models.FileTypePieData, 0, len(typeStats))
	if totalFiles > 0 {
		for ext, stats := range typeStats {
			percentage := (float64(stats.count) / float64(totalFiles)) * 100
			percentage = math.Round(percentage*10) / 10
			fileStats = append(fileStats, models.FileTypePieData{
				Extension:   ext,
				Files:       stats.count,
				Percentage:  percentage,
				SizeInBytes: stats.size,
			})
		}
		sort.Slice(fileStats, func(i, j int) bool {
			return fileStats[i].Files > fileStats[j].Files
		})
	}

	result := models.FileDistribution{
		Files:           totalFiles,
		SizeInBytes:     totalSize,
		FileTypePieData: fileStats,
	}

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
		Int("deleted_files", len(toDelete)).
		Msg("Completed file cleaning and statistics")
	return nil
}

// createFileInfo creates a FileInfo model for a given file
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

		if needsLock {
			s.largeImageSem.Lock()
			defer s.largeImageSem.Unlock()
		}

		var imageHash uint64
		//var previewData []byte
		s.timeTracker.TrackFunction("GetImagePreview", path, func() {
			//var err error
			//imageHash, previewData, err = utils.GetImagePreview(path)
			//if err != nil {
			//	s.logger.Error().Err(err).Msgf("Failed to generate image preview for %s", path)
			//}

			var err error
			imageHash, err = utils.GetImageHash(path)
			if err != nil {
				s.logger.Error().Err(err).Msgf("Failed to generate image preview for %s", path)
			}
		})

		if err == nil {
			//fileInfoModel.Preview = models.Preview{
			//	Data: previewData,
			//	Type: "image",
			//}
			//s.timeTracker.TrackFunction("PreviewCompress", path, func() {
			//	_ = fileInfoModel.Preview.Compress()
			//})
			fileInfoModel.Icon = imageHash
		}
	} else {

		var p models.Preview
		var err error

		s.timeTracker.TrackFunction("GeneratePreview", path, func() {
			p, err = s.previewer.GeneratePreview(path)
			if err != nil {
				s.logger.Error().
					Str("error", fmt.Sprintf("%.100s", err.Error())).
					Msg(fmt.Sprintf("%s Failed to generate preview: %.50s", path, err.Error()))
			}
		})

		s.timeTracker.TrackFunction("PreviewCompress", path, func() {
			_ = p.Compress()
		})
		fileInfoModel.Preview = p
	}

	return &fileInfoModel
}
