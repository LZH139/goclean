package cleaner

import (
	"fmt"
	"github.com/asdine/storm/v3"
	"github.com/asdine/storm/v3/q"
	"github.com/pterm/pterm"
	"github.com/rs/zerolog"
	"github.com/vitali-fedulov/images4"
	"goclean/db"
	"goclean/image"
	"goclean/models"
	"goclean/previewer"
	"goclean/utils"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type ScanProgress struct {
	TotalFiles    int
	Processed     int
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

func NewCleaner(rootDir string, PreviewFolder string) *Cleaner {
	logger := zerolog.New(os.Stdout).With().Timestamp().Logger()
	return &Cleaner{
		RootDir:       rootDir,
		PreviewFolder: PreviewFolder,
		logger:        logger,
	}
}

// IsScanning returns true if a scan is in progress
func (c *Cleaner) IsScanning() bool {
	c.scanMutex.Lock()
	defer c.scanMutex.Unlock()
	return c.isScanning
}

// countFiles quickly counts all files in the directory (excluding directories)
func (c *Cleaner) countFiles() (int, error) {
	count := 0
	err := filepath.WalkDir(c.RootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			c.logger.Error().Err(err).Str("path", path).Msg("Error during file count")
			return nil
		}
		if !d.IsDir() {
			count++
		}
		return nil
	})
	c.logger.Info().Int("total_files", count).Msg("Completed file count")
	return count, err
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

	c.scanMutex.Lock()
	c.isScanning = true
	c.scanProgress = ScanProgress{
		StartTime: time.Now(),
	}
	c.scanMutex.Unlock()
	c.logger.Info().Str("root_dir", c.RootDir).Msg("Starting directory scan")

	// Reset scanning status when done
	defer func() {
		c.scanMutex.Lock()
		c.isScanning = false
		c.scanMutex.Unlock()
		c.logger.Info().Msg("Scan completed")
	}()

	// First pass: count total files
	totalFiles, err := c.countFiles()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to count files")
		return fmt.Errorf("failed to count files: %v", err)
	}

	c.scanMutex.Lock()
	c.scanProgress.TotalFiles = totalFiles
	c.scanMutex.Unlock()
	c.logger.Info().Int("total_files", totalFiles).Msg("Total files to process")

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
	nextID := 1

	// Find the next available ID
	if len(existingFiles) > 0 {
		sort.Slice(existingFiles, func(i, j int) bool {
			return existingFiles[i].ID < existingFiles[j].ID
		})
		nextID = existingFiles[len(existingFiles)-1].ID + 1
	}
	c.logger.Debug().Int("next_id", nextID).Msg("Determined next file ID")

	previewerg := previewer.NewFilePreviewer(c.PreviewFolder)
	processed := 0

	err = filepath.WalkDir(c.RootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			c.logger.Error().Err(err).Str("path", path).Msg("Error during directory walk")
			return nil
		}
		if d.IsDir() {
			return nil
		}

		// Update progress
		c.scanMutex.Lock()
		c.scanProgress.CurrentFile = path
		c.scanProgress.Processed = processed
		// Calculate estimated time remaining
		if processed > 0 {
			elapsed := time.Since(c.scanProgress.StartTime)
			perFile := elapsed / time.Duration(processed)
			remaining := perFile * time.Duration(totalFiles-processed)
			c.scanProgress.EstimatedTime = remaining
		}
		c.scanMutex.Unlock()

		c.logger.Debug().
			Str("file", path).
			Int("processed", processed).
			Int("total", totalFiles).
			Msg("Processing file")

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
		existingFile, exists := existingFilesMap[path]
		if exists && existingFile.Hash == hash && hash != "" {
			// File hasn't changed, skip processing
			processed++
			c.logger.Debug().Str("path", path).Msg("File unchanged, skipping")
			return nil
		}

		// File is new or changed, proceed with processing
		fileType := utils.GetFileType(path)
		c.logger.Debug().Str("path", path).Str("type", fileType).Msg("Determined file type")

		// Calculate icon if it's an image
		var icon images4.IconT
		img, err := image.OpenImage(path)
		if err == nil {
			icon = images4.Icon(img)
			img = nil // Release image to help with GC
			c.logger.Debug().Str("path", path).Msg("Generated image icon")
		}

		// Generate preview
		preview, err := previewerg.GeneratePreview(path)
		if err != nil {
			c.logger.Error().
				Str("module", "preview_generator").
				Str("file_path", path).
				Err(err).
				Msg("failed to generate preview")
		} else {
			c.logger.Debug().
				Str("path", path).
				Str("preview", preview).
				Msg("Generated file preview")
		}

		// Create or update FileInfo model
		fileInfo := models.FileInfo{
			Name:     d.Name(),
			Path:     path,
			ModTime:  info.ModTime(),
			Size:     info.Size(),
			Type:     fileType,
			Hash:     hash,
			Icon:     icon,
			Preview:  preview,
			IsDelete: false,
		}

		// If file exists, update it with the same ID
		if exists {
			fileInfo.ID = existingFile.ID
			err = dbInstance.DB().Update(&fileInfo)
			if err != nil {
				c.logger.Error().Err(err).Str("path", path).Msg("Failed to update file info")
				pterm.Error.Printfln("Failed to update file info for %s: %v", path, err)
			} else {
				c.logger.Info().Str("path", path).Int("id", fileInfo.ID).Msg("Updated file info")
			}
		} else {
			// New file, assign a new ID
			fileInfo.ID = nextID
			nextID++
			err = dbInstance.DB().Save(&fileInfo)
			if err != nil {
				c.logger.Error().Err(err).Str("path", path).Msg("Failed to save file info")
				pterm.Error.Printfln("Failed to save file info for %s: %v", path, err)
			} else {
				c.logger.Info().Str("path", path).Int("id", fileInfo.ID).Msg("Saved new file info")
			}
		}

		processed++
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
				pterm.Error.Printfln("Failed to delete file info for %s: %v", path, err)
			} else {
				c.logger.Info().Str("path", path).Int("id", fileInfo.ID).Msg("Deleted file info")
			}
		}
	}

	c.logger.Info().Int("processed_files", processed).Msg("Scan finished")
	return nil
}

func (c *Cleaner) Stat() (models.FileDistribution, error) {
	c.logger.Info().Msg("Starting file statistics calculation")
	dbInstance, err := db.GetDB()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to initialize database")
		return models.FileDistribution{}, fmt.Errorf("failed to initialize database: %v", err)
	}

	var allFiles []models.FileInfo
	err = dbInstance.DB().Select(q.Eq("IsDelete", false)).Find(&allFiles)
	if err != nil && err != storm.ErrNotFound {
		c.logger.Error().Err(err).Msg("Failed to query files")
		return models.FileDistribution{}, fmt.Errorf("failed to query files: %v", err)
	}
	c.logger.Debug().Int("file_count", len(allFiles)).Msg("Retrieved files for stats")

	// Initialize fileStats as an empty slice rather than nil
	fileStats := make([]models.FileStat, 0)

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

		// Convert to FileStat slice
		for ext, stats := range typeStats {
			percentage := 0.0
			if totalFiles > 0 {
				percentage = (float64(stats.count) / float64(totalFiles)) * 100
				percentage = math.Round(percentage*10) / 10 // Round to 1 decimal place
			}
			fileStats = append(fileStats, models.FileStat{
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
		Files:       len(allFiles),
		SizeInBytes: utils.CalculateTotalSize(allFiles), // You might want to extract this to a function
		FileInfos:   fileStats,
	}
	c.logger.Info().
		Int("total_files", result.Files).
		Int64("total_size", result.SizeInBytes).
		Msg("Completed file statistics")
	return result, nil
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
	processed := make(map[int]bool) // Track processed file IDs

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

	// Sort fileInfos by file size (descending)
	sort.Slice(fileInfos, func(i, j int) bool {
		return fileInfos[i].SizeInBytes > fileInfos[j].SizeInBytes
	})

	c.logger.Info().Int("file_count", len(fileInfos)).Str("type", fileType).Msg("Completed files by type search")
	return fileInfos, nil
}

// MarkFilesForDeletion marks files as deleted in the database based on an array of IDs
func (c *Cleaner) MarkFilesForDeletion(ids []int) error {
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
			c.logger.Error().Err(err).Int("id", id).Msg("Failed to find file")
			pterm.Error.Printfln("Failed to find file with ID %d: %v", id, err)
			continue
		}

		// Mark as deleted
		fileInfo.IsDelete = true

		// Update the record
		err = dbInstance.DB().Update(&fileInfo)
		if err != nil {
			c.logger.Error().Err(err).Int("id", id).Str("path", fileInfo.Path).Msg("Failed to mark file as deleted")
			pterm.Error.Printfln("Failed to mark file ID %d as deleted: %v", id, err)
		} else {
			c.logger.Info().Int("id", id).Str("path", fileInfo.Path).Msg("Marked file for deletion")
			pterm.Success.Printfln("Marked file for deletion: %s", fileInfo.Path)
		}
	}

	c.logger.Info().Msg("Completed marking files for deletion")
	return nil
}

// DeleteFilesFromSystem permanently deletes files from the filesystem and database based on an array of IDs
func (c *Cleaner) DeleteFilesFromSystem(ids []int) error {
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
			c.logger.Error().Err(err).Int("id", id).Msg("Failed to find file")
			pterm.Error.Printfln("Failed to find file with ID %d: %v", id, err)
			continue
		}

		// Delete the actual file from filesystem
		err = os.Remove(fileInfo.Path)
		if err != nil {
			c.logger.Error().Err(err).Str("path", fileInfo.Path).Msg("Failed to delete file from filesystem")
			pterm.Error.Printfln("Failed to delete file from filesystem: %s, %v", fileInfo.Path, err)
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
			c.logger.Error().Err(err).Int("id", id).Msg("Failed to delete file record from database")
			pterm.Error.Printfln("Failed to delete file record from database: ID %d, %v", id, err)
		} else {
			c.logger.Info().Int("id", id).Str("path", fileInfo.Path).Msg("Deleted file from database")
			pterm.Success.Printfln("Successfully deleted file: %s", fileInfo.Path)
		}
	}

	c.logger.Info().Msg("Completed permanent file deletion")
	return nil
}
