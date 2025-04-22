package cleaner

import (
	"fmt"
	"github.com/asdine/storm/v3"
	"github.com/asdine/storm/v3/q"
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
	"image"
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

type ScanProgress struct {
	Total         int64
	Processed     int64
	CurrentFile   string
	StartTime     time.Time
	EstimatedTime time.Duration
}

type Cleaner struct {
	RootDir       string
	PreviewFolder string
	logger        zerolog.Logger

	// Scan status tracking
	scanMutex    sync.Mutex
	isScanning   bool
	scanProgress ScanProgress

	// 异步预览处理
	previewChan chan models.FileInfo

	ignorePathList []string
}

func NewCleaner(rootDir string) *Cleaner {

	c := &Cleaner{
		RootDir:        rootDir,
		PreviewFolder:  path.Join(config.GocleanPath, config.PreviewFolderName),
		logger:         log.Logger,
		previewChan:    make(chan models.FileInfo, 100000),
		ignorePathList: []string{},
	}

	// 忽略该程序自身的配置目录
	gocleanAbsPath, err := filepath.Abs(config.GocleanPath)
	if err != nil {
		c.logger.Warn().Err(err).Msg("Failed to get absolute path of gocleanPath")
		gocleanAbsPath = config.GocleanPath // Fallback to relative path
	}
	c.logger.Info().Str("ignored_path", gocleanAbsPath).Msg("Will ignore gocleanPath directory")

	selfPath, err := os.Executable()
	if err != nil {
		c.logger.Warn().Err(err).Msg("Failed to get executable path")
	} else {
		selfPath, err = filepath.Abs(selfPath)
		if err != nil {
			c.logger.Warn().Err(err).Msg("Failed to get absolute path of executable")
		}
	}
	c.logger.Info().Str("ignored_path", selfPath).Msg("Will ignore selfPath")

	c.ignorePathList = append(c.ignorePathList, gocleanAbsPath, selfPath)

	// 启动异步预览处理 goroutine
	go c.processPreviews()

	return c
}

// processPreviews 处理异步预览生成
func (c *Cleaner) processPreviews() {
	dbInstance, err := db.GetDB()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to initialize database for preview processing")
		return
	}

	pviewer := previewer.NewFilePreviewer(c.PreviewFolder)

	for task := range c.previewChan {

		if task.Preview != "" && utils.PathExists(path.Join(config.GocleanPath, config.PreviewFolderName, task.Preview)) {
			continue
		}

		// 生成预览
		preview, err := pviewer.GeneratePreview(task.Path)
		if err != nil {
			c.logger.Warn().Err(err).Str("path", task.Path).Msg("Failed to generate preview")
			continue
		}

		// 根据 ID 查找并更新 PreviewPath 字段
		var fileInfo models.FileInfo
		err = dbInstance.DB().One("ID", task.ID, &fileInfo)
		if err != nil {
			c.logger.Error().Err(err).Str("id", task.ID).Msg("Failed to find file info by ID")
			continue
		}

		fileInfo.Preview = preview
		err = dbInstance.DB().UpdateField(&fileInfo, "PreviewPath", preview)
		if err != nil {
			c.logger.Error().Err(err).Str("path", task.Path).Msg("Failed to update preview path")
		} else {
			c.logger.Debug().Str("path", task.Path).Str("preview", preview).Msg("Preview generated and saved")
		}
	}
}

// IsScanning returns true if a scan is in progress
func (c *Cleaner) IsScanning() bool {
	c.scanMutex.Lock()
	defer c.scanMutex.Unlock()
	return c.isScanning
}

func (c *Cleaner) setScanStart(totalFiles int64) {
	c.scanMutex.Lock()
	c.isScanning = true
	c.scanProgress = ScanProgress{
		StartTime: time.Now(),
		// +1 是因为后续还要更新文件简要
		Total: totalFiles + 1,
	}
	c.scanMutex.Unlock()
	c.logger.Info().Str("root_dir", c.RootDir).Msg("Starting directory scan")
}

func (c *Cleaner) setScanEnd() {
	c.scanMutex.Lock()
	c.isScanning = false
	c.scanMutex.Unlock()
	c.logger.Info().Msg("Scan completed")
}

func (c *Cleaner) updateScanProgress(currentPath string, processed int64) {
	c.scanMutex.Lock()
	c.scanProgress.CurrentFile = currentPath
	c.scanProgress.Processed = processed
	// Calculate estimated time remaining
	if processed > 0 {
		elapsed := time.Since(c.scanProgress.StartTime)
		perFile := elapsed / time.Duration(processed)
		remaining := perFile * time.Duration(c.scanProgress.Total-processed)
		c.scanProgress.EstimatedTime = remaining
	}
	c.scanMutex.Unlock()
	c.logger.Debug().
		Str("file", currentPath).
		Int64("processed", processed).
		Int64("total", c.scanProgress.Total).
		Msg("Processing file")
}

// GetScanProgress returns the current scan progress
func (c *Cleaner) GetScanProgress() ScanProgress {
	c.scanMutex.Lock()
	defer c.scanMutex.Unlock()
	return c.scanProgress
}

func (c *Cleaner) Scan() error {
	// 检查扫描是否开始，一次只能运行一个扫描程序
	if c.IsScanning() {
		c.logger.Warn().Msg("Scan already in progress")
		return fmt.Errorf("scan already in progress")
	}

	// 先遍历目录计算文件总数，经过测试该部分不会导致卡顿，稍微降低扫描速度速度
	totalFiles := int64(0)
	err := filepath.WalkDir(c.RootDir, func(path string, d fs.DirEntry, err error) error {
		time.Sleep(1 * time.Millisecond)
		if err != nil {
			c.logger.Error().Err(err).Str("path", path).Msg("Error during count walk")
			return nil // Log but continue
		}
		c.logger.Debug().Str("path", path).Bool("is_dir", d.IsDir()).Msg("Visiting path")
		absPath, err := filepath.Abs(path)
		if err != nil {
			c.logger.Warn().Err(err).Str("path", path).Msg("Failed to get absolute path")
			return nil
		}
		for _, ignorePath := range c.ignorePathList {
			if strings.HasPrefix(absPath, ignorePath) {
				if d.IsDir() {
					c.logger.Debug().Str("path", path).Msg("Skipping gocleanPath directory")
					return filepath.SkipDir
				}
				return nil
			}
		}

		if !d.IsDir() {
			totalFiles++
			c.logger.Debug().Str("path", path).Msg("Counting file")
		}
		return nil
	})
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to count files")
		return fmt.Errorf("failed to count files: %v", err)
	}
	c.logger.Info().Int64("total_files", totalFiles).Msg("Total files to process")

	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to count files")
		return fmt.Errorf("failed to count files: %v", err)
	}

	c.setScanStart(totalFiles)
	defer c.setScanEnd()
	c.logger.Info().Int64("total_files", totalFiles).Msg("Total files to process")

	// Initialize database
	dbInstance, err := db.GetDB()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to initialize database")
		return fmt.Errorf("failed to initialize database: %v", err)
	}
	c.logger.Debug().Msg("Database initialized")

	// 读取所有的文件出来方便待会查询
	var existingFiles []models.FileInfo
	err = dbInstance.DB().All(&existingFiles)
	if err != nil && err != storm.ErrNotFound {
		c.logger.Error().Err(err).Msg("Failed to retrieve existing files")
		return fmt.Errorf("failed to retrieve existing files: %v", err)
	}
	c.logger.Info().Int("existing_files", len(existingFiles)).Msg("Loaded existing files from database")

	// Create a map with path as key for quick lookups
	existingFileSummaryMap := make(map[string]models.FileSummary)
	for _, file := range existingFiles {
		existingFileSummaryMap[file.Path] = models.FileSummary{
			ID:   file.ID,
			Path: file.Path,
			Hash: file.Hash,
		}
	}
	// 释放以帮助回收内存，降低内存占用
	existingFiles = nil

	// Track which files we've seen during this scan
	seenPaths := make(map[string]bool)

	pviewer := previewer.NewFilePreviewer(c.PreviewFolder)
	processed := int64(0)

	var fileInfos []models.FileInfo
	err = filepath.WalkDir(c.RootDir, func(path string, d fs.DirEntry, err error) error {
		time.Sleep(1 * time.Millisecond)
		if err != nil {
			c.logger.Error().Err(err).Str("path", path).Msg("Error during directory walk")
			return nil
		}

		absPath, err := filepath.Abs(path)
		if err != nil {
			c.logger.Warn().Err(err).Str("path", path).Msg("Failed to get absolute path")
			return nil
		}
		for _, ignorePath := range c.ignorePathList {
			if strings.HasPrefix(absPath, ignorePath) {
				if d.IsDir() {
					c.logger.Debug().Str("path", path).Msg("Skipping gocleanPath directory")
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
			c.logger.Error().Err(err).Str("path", path).Msg("Failed to get file info")
			return nil // Continue walking
		}

		// 优化使用分块读取和快速hash
		hash, err := utils.CalculateFileHash(path)
		if err != nil {
			c.logger.Warn().Err(err).Str("path", path).Msg("Failed to calculate file hash")
			hash = ""
		}

		// Check if file exists in database and hash is the same
		var fileInfo models.FileInfo
		existingFile, exists := existingFileSummaryMap[path]
		if exists {
			if hash == "" {
				fileInfo = c.createFileInfo(info, path, hash, pviewer)
				fileInfo.ID = existingFile.ID
			} else {
				if existingFile.Hash != hash {
					fileInfo = c.createFileInfo(info, path, hash, pviewer)
					fileInfo.ID = existingFile.ID
				} else {
					goto updateProgress
				}
			}
		} else {
			fileInfo = c.createFileInfo(info, path, hash, pviewer)
			fileInfo.ID = uuid.New().String()
		}

		// 攒到一百个就更新，优化io
		fileInfos = append(fileInfos, fileInfo)
		if len(fileInfos) >= 100 {
			err = dbInstance.DB().Save(fileInfos)
			if err != nil {
				c.logger.Error().Err(err).Msg("Failed to save batch file infos")
			}
			fileInfos = nil
		}

	updateProgress:

		// 异步更新preview
		c.previewChan <- fileInfo

		processed++
		c.updateScanProgress(path, processed)

		return nil
	})

	if len(fileInfos) > 0 {
		err = dbInstance.DB().Save(fileInfos)
		if err != nil {
			c.logger.Error().Err(err).Msg("Failed to save remaining file infos")
		}
	}

	if err != nil {
		c.logger.Error().Err(err).Msg("Error during scan")
		return err
	}

	// 根据id一次性移除所有不存在的文件
	var toDelete []string
	for epath, fileInfo := range existingFileSummaryMap {
		if !seenPaths[epath] {
			toDelete = append(toDelete, fileInfo.ID)
		}
	}
	for _, fileId := range toDelete {
		err = dbInstance.DB().DeleteStruct(&models.FileInfo{ID: fileId})
		if err != nil {
			c.logger.Error().Err(err).Str("fileId", fileId).Msg("Failed to delete file info")
		}
	}

	// Calculate and save statistics to SystemInfo
	err = c.Stat()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to calculate file statistics")
		return fmt.Errorf("failed to calculate file statistics: %v", err)
	}

	processed++
	c.updateScanProgress("generated stat", processed)
	c.logger.Info().Int64("processed_files", processed).Msg("Scan finished")
	return nil
}

func (c *Cleaner) Stat() error {
	c.logger.Info().Msg("Starting file statistics calculation")
	dbInstance, err := db.GetDB()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to initialize database")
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
		var batchFiles []models.FileInfo
		err = dbInstance.DB().
			Select(q.Eq("IsDelete", false)).
			Limit(batchSize).
			Skip(offset).
			Find(&batchFiles)
		if err != nil && err != storm.ErrNotFound {
			c.logger.Error().Err(err).Msg("Failed to query files batch")
			return fmt.Errorf("failed to query files batch: %v", err)
		}
		if len(batchFiles) == 0 {
			break // 没有更多数据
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
		c.logger.Debug().Int("processed_files", offset).Msg("Processed batch for stats")
	}
	c.logger.Debug().Int("total_files", totalFiles).Msg("Retrieved files for stats")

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

	err = dbInstance.DB().Save(&systemInfo)
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to save system info")
		return fmt.Errorf("failed to save system info: %v", err)
	}

	c.logger.Info().
		Int("total_files", result.Files).
		Int64("total_size", result.SizeInBytes).
		Msg("Completed file statistics")
	return nil
}

func (c *Cleaner) GetStat() (models.FileDistribution, error) {
	c.logger.Info().Msg("Fetching file statistics")

	// Get the database instance
	dbInstance, err := db.GetDB()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to initialize database")
		return models.FileDistribution{}, fmt.Errorf("failed to initialize database: %v", err)
	}

	// Fetch the system info which contains the file statistics
	var systemInfo models.SystemInfo
	err = dbInstance.DB().Select(q.Eq("ID", config.SystemInfoId)).First(&systemInfo)
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to fetch system info")
		return models.FileDistribution{}, err
	}

	// Return the saved file statistics
	c.logger.Info().Msg("Successfully retrieved file statistics")
	return systemInfo.FileStat, nil
}

func (c *Cleaner) FindSameFiles() ([]models.FileGroupResponse, error) {
	c.logger.Info().Msg("Starting duplicate files search")
	dbInstance, err := db.GetDB()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to initialize database")
		return nil, err
	}

	var allFiles []models.FileInfo
	err = dbInstance.DB().Select(q.Eq("IsDelete", false), q.Not(q.Eq("Hash", ""))).Find(&allFiles)
	if err != nil {
		if err == storm.ErrNotFound {
			c.logger.Debug().Msg("No files found in database - returning empty result")
			return []models.FileGroupResponse{}, nil
		}

		c.logger.Error().Err(err).Msg("Failed to query files")
		return nil, err
	}

	c.logger.Debug().Int("file_count", len(allFiles)).Msg("Retrieved files for duplicate check")

	hashMap := make(map[string][]models.FileInfo)
	for _, file := range allFiles {
		if file.Hash != "" {
			hashMap[file.Hash] = append(hashMap[file.Hash], file)
		}
	}

	var groups []models.FileGroupResponse
	groupID := 1

	for _, files := range hashMap {
		if len(files) < 2 {
			continue
		}

		var infos []models.FileInfoResponse
		for _, f := range files {
			infos = append(infos, models.FileInfoResponse{
				ID:           f.ID,
				Name:         f.Name,
				ModifiedTime: f.ModTime.Format("2006-01-02"),
				Path:         f.Path,
				Preview:      f.Preview,
				Type:         f.Type,
				SizeInBytes:  f.Size,
			})
		}

		sort.Slice(infos, func(i, j int) bool {
			return infos[i].SizeInBytes > infos[j].SizeInBytes
		})

		groups = append(groups, models.FileGroupResponse{
			ID:        groupID,
			Name:      "same",
			FileInfos: infos,
		})
		groupID++
	}

	c.logger.Info().Int("duplicate_groups", len(groups)).Msg("Completed duplicate files search")
	return groups, nil
}

func (c *Cleaner) FindDeletedFiles() ([]models.FileGroupResponse, error) {
	c.logger.Info().Msg("Starting deleted files search")

	dbInstance, err := db.GetDB()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to initialize database")
		return nil, fmt.Errorf("failed to initialize database: %v", err)
	}

	// Query all files marked as deleted
	var deletedFiles []models.FileInfo
	err = dbInstance.DB().Select(q.Eq("IsDelete", true)).Find(&deletedFiles)
	if err != nil {
		// Handle "not found" as empty result, not an error
		if err == storm.ErrNotFound {
			c.logger.Debug().Msg("No deleted files found - returning empty result")
			return []models.FileGroupResponse{}, nil
		}
		c.logger.Error().Err(err).Msg("Failed to query deleted files")
		return nil, fmt.Errorf("failed to query deleted files: %v", err)
	}
	c.logger.Debug().Int("deleted_files", len(deletedFiles)).Msg("Retrieved deleted files")

	// Group files by type
	typeMap := make(map[string][]models.FileInfo)
	for _, file := range deletedFiles {
		typeMap[file.Type] = append(typeMap[file.Type], file)
	}

	// Convert to FileGroupResponse with total size tracking
	type groupWithSize struct {
		group     models.FileGroupResponse
		totalSize int64
	}
	var groupsWithSize []groupWithSize
	groupID := 1

	for _, files := range typeMap {
		if len(files) == 0 {
			continue
		}

		// Create FileInfoResponse for each file and calculate total size
		var infos []models.FileInfoResponse
		totalSize := int64(0)
		for _, f := range files {
			infos = append(infos, models.FileInfoResponse{
				ID:           f.ID,
				Name:         f.Name,
				ModifiedTime: f.ModTime.Format("2006-01-02"),
				Path:         f.Path,
				Preview:      f.Preview,
				Type:         f.Type,
				SizeInBytes:  f.Size,
			})
			totalSize += f.Size
		}

		// Sort files within group by size (descending)
		sort.Slice(infos, func(i, j int) bool {
			return infos[i].SizeInBytes > infos[j].SizeInBytes
		})

		// Create group
		group := models.FileGroupResponse{
			ID:        groupID,
			FileInfos: infos,
		}
		groupsWithSize = append(groupsWithSize, groupWithSize{
			group:     group,
			totalSize: totalSize,
		})
		groupID++
	}

	// Sort groups by total size (descending)
	sort.Slice(groupsWithSize, func(i, j int) bool {
		return groupsWithSize[i].totalSize > groupsWithSize[j].totalSize
	})

	// Extract sorted groups
	var groups []models.FileGroupResponse
	for i, g := range groupsWithSize {
		g.group.ID = i + 1 // Reassign IDs to maintain 1-based sequential order
		g.group.Name = g.group.FileInfos[0].Type
		groups = append(groups, g.group)
	}

	c.logger.Info().Int("deleted_groups", len(groups)).Msg("Completed deleted files search")
	return groups, nil
}

func (c *Cleaner) FindLargeFiles() ([]models.FileGroupResponse, error) {
	c.logger.Info().Msg("Starting large files search with size grouping")
	dbInstance, err := db.GetDB()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to initialize database")
		return nil, fmt.Errorf("failed to initialize database: %v", err)
	}

	// Define size thresholds in bytes
	const (
		MB = 1024 * 1024
		GB = 1024 * MB
		TB = 1024 * GB
	)

	// Define size groups with names and thresholds (in bytes)
	sizeGroups := []struct {
		name      string
		threshold int64
	}{
		{">1TB", 1 * TB},
		{">500GB", 500 * GB},
		{">100GB", 100 * GB},
		{">10GB", 10 * GB},
		{">1GB", 1 * GB},
		{">500MB", 500 * MB},
		{">100MB", 100 * MB},
		{">50MB", 50 * MB},
	}

	// Query all files not marked for deletion and >= 50MB
	var largeFiles []models.FileInfo
	err = dbInstance.DB().Select(q.Eq("IsDelete", false), q.Gte("Size", 50*MB)).Find(&largeFiles)
	if err != nil {
		// Handle "not found" as empty result, not an error
		if err == storm.ErrNotFound {
			c.logger.Debug().Msg("No large files found - returning empty result")
			return []models.FileGroupResponse{}, nil
		}
		c.logger.Error().Err(err).Msg("Failed to query large files")
		return nil, fmt.Errorf("failed to query large files: %v", err)
	}
	c.logger.Debug().Int("large_files", len(largeFiles)).Msg("Retrieved large files")

	// Sort files by size (descending) to optimize grouping
	sort.Slice(largeFiles, func(i, j int) bool {
		return largeFiles[i].Size > largeFiles[j].Size
	})

	// Group files by size thresholds
	fileGroups := make(map[string][]models.FileInfoResponse)

	// Categorize each file into appropriate size group
	for _, file := range largeFiles {
		// Find appropriate size group for this file
		for _, group := range sizeGroups {
			if file.Size >= group.threshold {
				fileGroups[group.name] = append(fileGroups[group.name], models.FileInfoResponse{
					ID:           file.ID,
					Name:         file.Name,
					ModifiedTime: file.ModTime.Format("2006-01-02"),
					Path:         file.Path,
					Preview:      file.Preview,
					Type:         file.Type,
					SizeInBytes:  file.Size,
				})
				break // File is placed in first matching group (largest one)
			}
		}
	}

	// Convert to FileGroupResponse in the specified order (largest to smallest)
	var groups []models.FileGroupResponse
	for i, group := range sizeGroups {
		if files, exists := fileGroups[group.name]; exists && len(files) > 0 {
			groups = append(groups, models.FileGroupResponse{
				ID:        i + 1,
				Name:      group.name,
				FileInfos: files,
			})
		}
	}

	c.logger.Info().Int("size_groups", len(groups)).Msg("Completed large files search")
	return groups, nil
}

func (c *Cleaner) FindSimilarImages() ([]models.FileGroupResponse, error) {
	c.logger.Info().Msg("Starting similar images search")

	dbInstance, err := db.GetDB()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to initialize database")
		return nil, fmt.Errorf("failed to initialize database: %v", err)
	}

	// Query all non-deleted image files
	var imageFiles []models.FileInfo
	err = dbInstance.DB().Select(
		q.Eq("IsDelete", false),
		q.In("Type", []string{"jpg", "jpeg", "png", "gif", "bmp", "webp", "tiff", "tif"}),
	).Find(&imageFiles)
	if err != nil {
		// Handle "not found" as empty result, not an error
		if err == storm.ErrNotFound {
			c.logger.Debug().Msg("No image files found - returning empty result")
			return []models.FileGroupResponse{}, nil
		}
		c.logger.Error().Err(err).Msg("Failed to query image files")
		return nil, fmt.Errorf("failed to query image files: %v", err)
	}
	c.logger.Debug().Int("image_files", len(imageFiles)).Msg("Retrieved image files")

	// Group similar images
	var groups []models.FileGroupResponse
	groupID := 1
	processed := make(map[string]bool) // Track processed file IDs

	for i, file1 := range imageFiles {
		if processed[file1.ID] {
			continue
		}

		var similarFiles []models.FileInfo
		similarFiles = append(similarFiles, file1)
		processed[file1.ID] = true

		// Compare with remaining files
		for j := i + 1; j < len(imageFiles); j++ {
			file2 := imageFiles[j]
			if processed[file2.ID] {
				continue
			}

			// Check if images are similar (invalid icons will fail comparison)
			if images4.Similar(file1.Icon, file2.Icon) {
				similarFiles = append(similarFiles, file2)
				processed[file2.ID] = true
				c.logger.Debug().
					Str("file1", file1.Path).
					Str("file2", file2.Path).
					Msg("Found similar images")
			}
		}

		// Only include groups with at least 2 similar images
		if len(similarFiles) < 2 {
			continue
		}

		// Convert to FileInfoResponse and sort by size
		var infos []models.FileInfoResponse
		for _, f := range similarFiles {
			infos = append(infos, models.FileInfoResponse{
				ID:           f.ID,
				Name:         f.Name,
				ModifiedTime: f.ModTime.Format("2006-01-02"),
				Path:         f.Path,
				Preview:      f.Preview,
				Type:         f.Type,
				SizeInBytes:  f.Size,
			})
		}

		// Sort by size (descending)
		sort.Slice(infos, func(i, j int) bool {
			return infos[i].SizeInBytes > infos[j].SizeInBytes
		})

		groups = append(groups, models.FileGroupResponse{
			ID:        groupID,
			Name:      "similar",
			FileInfos: infos,
		})
		groupID++
	}

	// Sort groups by total size
	sort.Slice(groups, func(i, j int) bool {
		totalSizeI := int64(0)
		for _, info := range groups[i].FileInfos {
			totalSizeI += info.SizeInBytes
		}
		totalSizeJ := int64(0)
		for _, info := range groups[j].FileInfos {
			totalSizeJ += info.SizeInBytes
		}
		return totalSizeI > totalSizeJ
	})

	c.logger.Info().Int("similar_image_groups", len(groups)).Msg("Completed similar images search")
	return groups, nil
}

func (c *Cleaner) FindFilesByType(fileType string) ([]models.FileInfoResponse, error) {
	c.logger.Info().Str("type", fileType).Msg("Starting files by type search")
	dbInstance, err := db.GetDB()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to initialize database")
		return nil, fmt.Errorf("failed to initialize database: %v", err)
	}

	// Query all non-deleted files of the specified type
	var files []models.FileInfo
	err = dbInstance.DB().Select(q.Eq("IsDelete", false), q.Eq("Type", fileType)).Find(&files)
	if err != nil {
		// Handle "not found" as empty result, not an error
		if err == storm.ErrNotFound {
			c.logger.Debug().Str("type", fileType).Msg("No files found - returning empty result")
			return []models.FileInfoResponse{}, nil
		}

		c.logger.Error().Err(err).Str("type", fileType).Msg("Failed to query files by type")
		return nil, fmt.Errorf("failed to query files by type: %v", err)
	}
	c.logger.Debug().Int("file_count", len(files)).Str("type", fileType).Msg("Retrieved files by type")

	// Create a FileInfoResponse for each file
	var fileInfos []models.FileInfoResponse
	for _, file := range files {
		fileInfos = append(fileInfos, models.FileInfoResponse{
			ID:           file.ID,
			Name:         file.Name,
			ModifiedTime: file.ModTime.Format("2006-01-02"),
			Path:         file.Path,
			Preview:      file.Preview,
			Type:         file.Type,
			SizeInBytes:  file.Size,
		})
	}

	// Sort fileInfos by modified time (descending, most recent first)
	sort.Slice(fileInfos, func(i, j int) bool {
		ti, _ := time.Parse("2006-01-02", fileInfos[i].ModifiedTime)
		tj, _ := time.Parse("2006-01-02", fileInfos[j].ModifiedTime)
		return ti.After(tj)
	})

	c.logger.Info().Int("file_count", len(fileInfos)).Str("type", fileType).Msg("Completed files by type search")
	return fileInfos, nil
}

// MarkFilesForDeletion marks files as deleted in the database based on an array of IDs
func (c *Cleaner) MarkFilesForDeletion(ids []string) error {
	c.logger.Info().Int("file_count", len(ids)).Msg("Starting mark files for deletion")
	dbInstance, err := db.GetDB()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to initialize database")
		return fmt.Errorf("failed to initialize database: %v", err)
	}

	// 批量查询文件
	const batchSize = 500
	var affectedFiles []models.FileInfo
	for i := 0; i < len(ids); i += batchSize {
		end := i + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		batchIds := ids[i:end]

		var batchFiles []models.FileInfo
		err = dbInstance.DB().Select(q.In("ID", batchIds)).Find(&batchFiles)
		if err != nil && err != storm.ErrNotFound {
			c.logger.Error().Err(err).Msg("Failed to query batch files")
			continue
		}
		affectedFiles = append(affectedFiles, batchFiles...)
	}

	// 批量更新 IsDelete 字段
	for i, _ := range affectedFiles {
		affectedFiles[i].IsDelete = true
	}
	if len(affectedFiles) > 0 {
		err = dbInstance.DB().Save(affectedFiles)
		if err != nil {
			c.logger.Error().Err(err).Msg("Failed to mark files as deleted")
		} else {
			for _, file := range affectedFiles {
				c.logger.Info().Str("id", file.ID).Str("path", file.Path).Msg("Marked file for deletion")
			}
		}
	}

	// 更新统计信息
	err = c.updateStatsAfterDeletion(affectedFiles)
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to update stats after marking files for deletion")
	}

	c.logger.Info().Msg("Completed marking files for deletion")
	return nil
}

// RestoreFiles 取消文件的删除标记
func (c *Cleaner) RestoreFiles(ids []string) error {
	c.logger.Info().Int("file_count", len(ids)).Msg("Starting restore files operation")
	dbInstance, err := db.GetDB()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to initialize database")
		return fmt.Errorf("failed to initialize database: %v", err)
	}

	// 批量查询文件
	const batchSize = 500
	var affectedFiles []models.FileInfo
	for i := 0; i < len(ids); i += batchSize {
		end := i + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		batchIds := ids[i:end]

		var batchFiles []models.FileInfo
		err = dbInstance.DB().Select(q.In("ID", batchIds)).Find(&batchFiles)
		if err != nil && err != storm.ErrNotFound {
			c.logger.Error().Err(err).Msg("Failed to query batch files")
			continue
		}
		affectedFiles = append(affectedFiles, batchFiles...)
	}

	// 批量更新 IsDelete 字段
	for _, file := range affectedFiles {
		err = dbInstance.DB().UpdateField(&file, "IsDelete", false)
		if err != nil {
			c.logger.Error().Err(err).Str("id", file.ID).Str("path", file.Path).Msg("Failed to restore file")
		} else {
			c.logger.Info().Str("id", file.ID).Str("path", file.Path).Msg("File restored")
		}
	}

	// 更新统计信息
	err = c.updateStatsAfterRestore(affectedFiles)
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to update stats after restoring files")
	}

	c.logger.Info().Msg("Completed restoring files")
	return nil
}

// DeleteFilesFromSystem permanently deletes files from the filesystem and database based on an array of IDs
func (c *Cleaner) DeleteFilesFromSystem(ids []string) error {
	c.logger.Info().Int("file_count", len(ids)).Msg("Starting permanent file deletion")
	dbInstance, err := db.GetDB()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to initialize database")
		return fmt.Errorf("failed to initialize database: %v", err)
	}

	for _, id := range ids {
		// Fetch the file record
		var fileInfo models.FileInfo
		err := dbInstance.DB().One("ID", id, &fileInfo)
		if err != nil {
			c.logger.Error().Err(err).Str("id", id).Msg("Failed to find file")
			continue
		}

		// Delete the actual file from filesystem
		err = os.Remove(fileInfo.Path)
		if err != nil {
			c.logger.Error().Err(err).Str("path", fileInfo.Path).Msg("Failed to delete file from filesystem")
			continue
		}
		c.logger.Debug().Str("path", fileInfo.Path).Msg("Deleted file from filesystem")

		// Delete any preview file if it exists
		if fileInfo.Preview != "" {
			previewPath := filepath.Join(c.PreviewFolder, filepath.Base(fileInfo.Preview))
			err = os.Remove(previewPath)
			if err != nil {
				c.logger.Warn().Err(err).Str("preview_path", previewPath).Msg("Failed to delete preview file")
			} else {
				c.logger.Debug().Str("preview_path", previewPath).Msg("Deleted preview file")
			}
		}

		// Delete from database
		err = dbInstance.DB().DeleteStruct(&fileInfo)
		if err != nil {
			c.logger.Error().Err(err).Str("id", id).Msg("Failed to delete file record from database")
		} else {
			c.logger.Info().Str("id", id).Str("path", fileInfo.Path).Msg("Deleted file from database")
		}
	}

	c.logger.Info().Msg("Completed permanent file deletion")
	return nil
}

func (c *Cleaner) GeneratePreviewByID(fileID string) (image.Image, error) {
	c.logger.Info().Str("file_id", fileID).Msg("Generating preview for file")

	// Get the database instance
	dbInstance, err := db.GetDB()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to initialize database")
		return nil, fmt.Errorf("failed to initialize database: %v", err)
	}

	// Fetch the file info by ID
	var fileInfo models.FileInfo
	err = dbInstance.DB().Select(q.Eq("ID", fileID)).First(&fileInfo)
	if err != nil {
		c.logger.Error().Err(err).Str("file_id", fileID).Msg("Failed to fetch file info")
		return nil, fmt.Errorf("failed to fetch file info: %v", err)
	}

	// Generate preview using ClearPreview
	img, err := previewer.ClearPreview(fileInfo.Path)
	if err != nil {
		c.logger.Error().Err(err).Str("path", fileInfo.Path).Msg("Failed to generate preview")
		return nil, fmt.Errorf("failed to generate preview: %v", err)
	}

	c.logger.Info().Str("file_id", fileID).Str("path", fileInfo.Path).Msg("Successfully generated preview")
	return img, nil
}

func (c *Cleaner) createFileInfo(fileInfo fs.FileInfo, path string, hash string, previewer *previewer.FilePreviewer) models.FileInfo {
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

// updateStatsAfterDeletion 增量更新统计信息（标记删除）
func (c *Cleaner) updateStatsAfterDeletion(files []models.FileInfo) error {
	dbInstance, err := db.GetDB()
	if err != nil {
		return fmt.Errorf("failed to initialize database: %v", err)
	}

	// 读取现有 SystemInfo
	var systemInfo models.SystemInfo
	err = dbInstance.DB().One("ID", config.SystemInfoId, &systemInfo)
	if err != nil && err != storm.ErrNotFound {
		return fmt.Errorf("failed to load system info: %v", err)
	}

	// 如果没有文件，直接返回
	if len(files) == 0 {
		return nil
	}

	// 更新统计数据
	stats := systemInfo.FileStat
	stats.Files -= len(files)
	stats.SizeInBytes -= calculateTotalSize(files)

	// 更新 FileTypePieData
	typeChanges := make(map[string]struct {
		count int
		size  int64
	})
	for _, file := range files {
		typeChanges[file.Type] = struct {
			count int
			size  int64
		}{
			count: typeChanges[file.Type].count + 1,
			size:  typeChanges[file.Type].size + file.Size,
		}
	}

	newPieData := make([]models.FileTypePieData, 0, len(stats.FileTypePieData))
	for _, pie := range stats.FileTypePieData {
		if change, exists := typeChanges[pie.Extension]; exists {
			pie.Files -= change.count
			pie.SizeInBytes -= change.size
		}
		if pie.Files > 0 {
			pie.Percentage = (float64(pie.Files) / float64(stats.Files)) * 100
			pie.Percentage = math.Round(pie.Percentage*10) / 10
			newPieData = append(newPieData, pie)
		}
	}
	stats.FileTypePieData = newPieData

	// 保存更新后的 SystemInfo
	systemInfo.FileStat = stats
	systemInfo.LastScanTime = time.Now()
	err = dbInstance.DB().Save(&systemInfo)
	if err != nil {
		return fmt.Errorf("failed to save system info: %v", err)
	}

	return nil
}

// updateStatsAfterRestore 增量更新统计信息（恢复文件）
func (c *Cleaner) updateStatsAfterRestore(files []models.FileInfo) error {
	dbInstance, err := db.GetDB()
	if err != nil {
		return fmt.Errorf("failed to initialize database: %v", err)
	}

	// 读取现有 SystemInfo
	var systemInfo models.SystemInfo
	err = dbInstance.DB().One("ID", config.SystemInfoId, &systemInfo)
	if err != nil && err != storm.ErrNotFound {
		return fmt.Errorf("failed to load system info: %v", err)
	}

	// 如果没有文件，直接返回
	if len(files) == 0 {
		return nil
	}

	// 更新统计数据
	stats := systemInfo.FileStat
	stats.Files += len(files)
	stats.SizeInBytes += calculateTotalSize(files)

	// 更新 FileTypePieData
	typeChanges := make(map[string]struct {
		count int
		size  int64
	})
	for _, file := range files {
		typeChanges[file.Type] = struct {
			count int
			size  int64
		}{
			count: typeChanges[file.Type].count + 1,
			size:  typeChanges[file.Type].size + file.Size,
		}
	}

	newPieData := stats.FileTypePieData
	for ext, change := range typeChanges {
		found := false
		for i, pie := range newPieData {
			if pie.Extension == ext {
				newPieData[i].Files += change.count
				newPieData[i].SizeInBytes += change.size
				newPieData[i].Percentage = (float64(newPieData[i].Files) / float64(stats.Files)) * 100
				newPieData[i].Percentage = math.Round(newPieData[i].Percentage*10) / 10
				found = true
				break
			}
		}
		if !found {
			percentage := (float64(change.count) / float64(stats.Files)) * 100
			percentage = math.Round(percentage*10) / 10
			newPieData = append(newPieData, models.FileTypePieData{
				Extension:   ext,
				Files:       change.count,
				Percentage:  percentage,
				SizeInBytes: change.size,
			})
		}
	}
	stats.FileTypePieData = newPieData

	// 保存更新后的 SystemInfo
	systemInfo.FileStat = stats
	systemInfo.LastScanTime = time.Now()
	err = dbInstance.DB().Save(&systemInfo)
	if err != nil {
		return fmt.Errorf("failed to save system info: %v", err)
	}

	return nil
}

// calculateTotalSize 计算文件总大小
func calculateTotalSize(files []models.FileInfo) int64 {
	var totalSize int64
	for _, file := range files {
		totalSize += file.Size
	}
	return totalSize
}
