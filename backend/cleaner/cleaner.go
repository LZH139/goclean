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
}

func NewCleaner(rootDir string) *Cleaner {

	return &Cleaner{
		RootDir:       rootDir,
		PreviewFolder: path.Join(config.GocleanPath, config.PreviewFolderName),
		logger:        log.Logger,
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
	// Check if scan is already running
	if c.IsScanning() {
		c.logger.Warn().Msg("Scan already in progress")
		return fmt.Errorf("scan already in progress")
	}

	// Get absolute path of gocleanPath to ignore
	gocleanAbsPath, err := filepath.Abs(config.GocleanPath)
	if err != nil {
		c.logger.Warn().Err(err).Msg("Failed to get absolute path of gocleanPath")
		gocleanAbsPath = config.GocleanPath // Fallback to relative path
	}

	c.logger.Info().Str("ignored_path", gocleanAbsPath).Msg("Will ignore gocleanPath directory")

	// First pass: count total files (excluding gocleanPath)
	totalFiles := int64(0)
	err = filepath.WalkDir(c.RootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}

		// Skip gocleanPath directory
		absPath, err := filepath.Abs(path)
		if err == nil && strings.HasPrefix(absPath, gocleanAbsPath) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if !d.IsDir() {
			totalFiles++
		}
		return nil
	})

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

	// Load all existing files into a map for quick lookup
	var existingFiles []models.FileInfo
	err = dbInstance.DB().All(&existingFiles)
	if err != nil && err != storm.ErrNotFound {
		c.logger.Error().Err(err).Msg("Failed to retrieve existing files")
		return fmt.Errorf("failed to retrieve existing files: %v", err)
	}
	c.logger.Info().Int("existing_files", len(existingFiles)).Msg("Loaded existing files from database")

	// Create a map with path as key for quick lookups
	existingFilesMap := make(map[string]models.FileInfo)
	for _, file := range existingFiles {
		existingFilesMap[file.Path] = file
	}

	// Track which files we've seen during this scan
	seenPaths := make(map[string]bool)

	pviewer := previewer.NewFilePreviewer(c.PreviewFolder)
	processed := int64(0)

	err = filepath.WalkDir(c.RootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			c.logger.Error().Err(err).Str("path", path).Msg("Error during directory walk")
			return nil
		}

		// Skip gocleanPath directory
		absPath, err := filepath.Abs(path)
		if err == nil && strings.HasPrefix(absPath, gocleanAbsPath) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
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

		// Calculate hash
		hash, err := utils.CalculateFileHash(path)
		if err != nil {
			c.logger.Warn().Err(err).Str("path", path).Msg("Failed to calculate file hash")
			hash = ""
		}

		// Check if file exists in database and hash is the same
		var fileInfo models.FileInfo
		existingFile, exists := existingFilesMap[path]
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

		err = dbInstance.DB().Save(&fileInfo)
		if err != nil {
			c.logger.Error().Err(err).Str("path", path).Msg("Failed to save file info")
		} else {
			c.logger.Info().Str("path", path).Str("id", fileInfo.ID).Msg("Saved new file info")
		}

	updateProgress:

		processed++
		c.updateScanProgress(path, processed)

		return nil
	})

	if err != nil {
		c.logger.Error().Err(err).Msg("Error during scan")
		return err
	}

	// Remove files that no longer exist on disk
	for path, fileInfo := range existingFilesMap {
		if !seenPaths[path] {
			err = dbInstance.DB().DeleteStruct(&fileInfo)
			if err != nil {
				c.logger.Error().Err(err).Str("path", path).Msg("Failed to delete file info")
			} else {
				c.logger.Info().Str("path", path).Str("id", fileInfo.ID).Msg("Deleted file info")
			}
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

	var allFiles []models.FileInfo
	err = dbInstance.DB().Select(q.Eq("IsDelete", false)).Find(&allFiles)
	if err != nil && err != storm.ErrNotFound {
		c.logger.Error().Err(err).Msg("Failed to query files")
		return fmt.Errorf("failed to query files: %v", err)
	}
	c.logger.Debug().Int("file_count", len(allFiles)).Msg("Retrieved files for stats")

	// Initialize fileStats as an empty slice rather than nil
	fileStats := make([]models.FileTypePieData, 0)

	// Only process statistics if there are files
	if len(allFiles) > 0 {
		// Aggregate statistics by file type
		typeStats := make(map[string]struct {
			count int
			size  int64
		})
		totalFiles := 0
		totalSize := int64(0)

		for _, file := range allFiles {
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

		// Convert to FileTypePieData slice
		for ext, stats := range typeStats {
			percentage := 0.0
			if totalFiles > 0 {
				percentage = (float64(stats.count) / float64(totalFiles)) * 100
				percentage = math.Round(percentage*10) / 10 // Round to 1 decimal place
			}
			fileStats = append(fileStats, models.FileTypePieData{
				Extension:   ext,
				Files:       stats.count,
				Percentage:  percentage,
				SizeInBytes: stats.size,
			})
		}

		// Sort by number of files (descending)
		sort.Slice(fileStats, func(i, j int) bool {
			return fileStats[i].Files > fileStats[j].Files
		})
	}

	result := models.FileDistribution{
		Files:           len(allFiles),
		SizeInBytes:     utils.CalculateTotalSize(allFiles), // You might want to extract this to a function
		FileTypePieData: fileStats,
	}

	// Create or update SystemInfo
	systemInfo := models.SystemInfo{
		ID:           config.SystemInfoId,
		LastScanTime: time.Now(),
		FileStat:     result,
	}

	err = dbInstance.DB().Save(&systemInfo)
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to save system info")
	}
	c.logger.Info().Msg("Saved system info with file statistics")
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

	for _, id := range ids {
		// Fetch the file record
		var fileInfo models.FileInfo
		err := dbInstance.DB().One("ID", id, &fileInfo)
		if err != nil {
			c.logger.Error().Err(err).Str("id", id).Msg("Failed to find file")
			continue
		}

		// Mark as deleted
		fileInfo.IsDelete = true

		// Update the record
		err = dbInstance.DB().Update(&fileInfo)
		if err != nil {
			c.logger.Error().Err(err).Str("id", id).Str("path", fileInfo.Path).Msg("Failed to mark file as deleted")
		} else {
			c.logger.Info().Str("id", id).Str("path", fileInfo.Path).Msg("Marked file for deletion")
		}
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

	for _, id := range ids {
		// 查找文件记录
		var fileInfo models.FileInfo
		err := dbInstance.DB().One("ID", id, &fileInfo)
		if err != nil {
			c.logger.Error().Err(err).Str("id", id).Msg("Failed to find file")
			continue
		}

		// 更新记录
		err = dbInstance.DB().UpdateField(&fileInfo, "IsDelete", false)
		if err != nil {
			c.logger.Error().Err(err).Str("id", id).Str("path", fileInfo.Path).Msg("Failed to restore file")
		} else {
			c.logger.Info().Str("id", id).Str("path", fileInfo.Path).Msg("File restored")
		}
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
	img, err := imageReader.ClearPreview(fileInfo.Path)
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

	// Generate preview
	preview, err := previewer.GeneratePreview(path)
	if err != nil {
		log.Logger.Error().
			Str("module", "preview_generator").
			Str("file_path", path).
			Err(err).
			Msg("failed to generate preview")
	} else {
		log.Logger.Debug().
			Str("path", path).
			Str("preview", preview).
			Msg("Generated file preview")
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
		Preview:  preview,
		IsDelete: false,
	}
}
