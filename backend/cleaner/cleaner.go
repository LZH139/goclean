package cleaner

import (
	"fmt"
	"github.com/rs/zerolog"
	"github.com/vitali-fedulov/images4"
	"goclean/config"
	"goclean/db"
	"goclean/log"
	"goclean/models"
	"goclean/previewer"
	"goclean/utils"
	"image"
	"math"
	"os"
	"path"
	"path/filepath"
	"sort"
	"time"
)

type Cleaner struct {
	logger        zerolog.Logger
	previewFolder string
}

func NewCleaner() *Cleaner {
	c := &Cleaner{
		logger:        log.Logger,
		previewFolder: path.Join(config.GocleanPath, config.PreviewFolderName),
	}
	return c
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
	systemInfo, err := dbInstance.GetSystemInfo()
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

	isDelete := false
	allFiles, err := dbInstance.FindFilesByQuery(db.Query{
		IsDelete: &isDelete,
		Hash:     nil, // 不为空的 Hash 由后续逻辑过滤
	})
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to query files")
		return nil, err
	}
	if len(allFiles) == 0 {
		c.logger.Debug().Msg("No files found in database - returning empty result")
		return []models.FileGroupResponse{}, nil
	}

	c.logger.Debug().Int("file_count", len(allFiles)).Msg("Retrieved files for duplicate check")

	hashMap := make(map[string][]*models.FileInfo)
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

	isDelete := true
	deletedFiles, err := dbInstance.FindFilesByQuery(db.Query{
		IsDelete: &isDelete,
	})
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to query deleted files")
		return nil, fmt.Errorf("failed to query deleted files: %v", err)
	}
	if len(deletedFiles) == 0 {
		c.logger.Debug().Msg("No deleted files found - returning empty result")
		return []models.FileGroupResponse{}, nil
	}
	c.logger.Debug().Int("deleted_files", len(deletedFiles)).Msg("Retrieved deleted files")

	// Group files by type
	typeMap := make(map[string][]*models.FileInfo)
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
	isDelete := false
	minSize := int64(50 * MB)
	largeFiles, err := dbInstance.FindFilesByQuery(db.Query{
		IsDelete: &isDelete,
		MinSize:  &minSize,
	})
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to query large files")
		return nil, fmt.Errorf("failed to query large files: %v", err)
	}
	if len(largeFiles) == 0 {
		c.logger.Debug().Msg("No large files found - returning empty result")
		return []models.FileGroupResponse{}, nil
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
	isDelete := false
	imageFiles, err := dbInstance.FindFilesByQuery(db.Query{
		IsDelete: &isDelete,
		Types:    []string{"jpg", "jpeg", "png", "gif", "bmp", "webp", "tiff", "tif"},
	})
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to query image files")
		return nil, fmt.Errorf("failed to query image files: %v", err)
	}
	if len(imageFiles) == 0 {
		c.logger.Debug().Msg("No image files found - returning empty result")
		return []models.FileGroupResponse{}, nil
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

		var similarFiles []*models.FileInfo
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
	isDelete := false
	files, err := dbInstance.FindFilesByQuery(db.Query{
		IsDelete: &isDelete,
		Type:     &fileType,
	})
	if err != nil {
		c.logger.Error().Err(err).Str("type", fileType).Msg("Failed to query files by type")
		return nil, fmt.Errorf("failed to query files by type: %v", err)
	}
	if len(files) == 0 {
		c.logger.Debug().Str("type", fileType).Msg("No files found - returning empty result")
		return []models.FileInfoResponse{}, nil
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
	var affectedFiles []*models.FileInfo
	for i := 0; i < len(ids); i += batchSize {
		end := i + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		batchIds := ids[i:end]

		var batchFiles []*models.FileInfo
		batchFiles, err = dbInstance.FindFilesByIDs(batchIds)
		if err != nil {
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
		for i, file := range affectedFiles {
			err = dbInstance.UpdateFileInfoField(file.ID, "IsDelete", true)
			if err != nil {
				c.logger.Error().Err(err).Str("id", file.ID).Str("path", file.Path).Int("index", i).Msg("Failed to mark file as deleted")
			} else {
				c.logger.Info().Str("id", file.ID).Str("path", file.Path).Msg("Marked file for deletion")
			}
		}
		c.logger.Debug().Int("batch_size", len(affectedFiles)).Msg("Processed batch file infos")
	}

	// 更新统计信息
	err = c.updateStatsAfterDeletion(affectedFiles)
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to update stats after marking files for deletion")
	}

	c.logger.Info().Msg("Completed marking files for deletion")
	return nil
}

// updateStatsAfterDeletion 增量更新统计信息（标记删除）
func (c *Cleaner) updateStatsAfterDeletion(files []*models.FileInfo) error {
	dbInstance, err := db.GetDB()
	if err != nil {
		return fmt.Errorf("failed to initialize database: %v", err)
	}

	// 读取现有 SystemInfo
	systemInfo, err := dbInstance.GetSystemInfo()
	if err != nil {
		return fmt.Errorf("failed to load system info: %v", err)
	}

	// 如果没有文件，直接返回
	if len(files) == 0 {
		return nil
	}

	// 更新统计数据
	stats := systemInfo.FileStat
	stats.Files -= len(files)
	stats.SizeInBytes -= utils.CalculateTotalSize(files)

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
	// 保存更新后的 SystemInfo
	systemInfo.FileStat = stats
	systemInfo.LastScanTime = time.Now()
	err = dbInstance.SaveSystemInfo(systemInfo)
	if err != nil {
		return fmt.Errorf("failed to save system info: %v", err)
	}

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
	var affectedFiles []*models.FileInfo
	for i := 0; i < len(ids); i += batchSize {
		end := i + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		batchIds := ids[i:end]

		var batchFiles []*models.FileInfo
		batchFiles, err = dbInstance.FindFilesByIDs(batchIds)
		if err != nil {
			c.logger.Error().Err(err).Msg("Failed to query batch files")
			continue
		}
		affectedFiles = append(affectedFiles, batchFiles...)
	}

	// 批量更新 IsDelete 字段
	for _, file := range affectedFiles {
		err = dbInstance.UpdateFileInfoField(file.ID, "IsDelete", false)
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

// updateStatsAfterRestore 增量更新统计信息（恢复文件）
func (c *Cleaner) updateStatsAfterRestore(files []*models.FileInfo) error {
	dbInstance, err := db.GetDB()
	if err != nil {
		return fmt.Errorf("failed to initialize database: %v", err)
	}

	// 读取现有 SystemInfo
	systemInfo, err := dbInstance.GetSystemInfo()
	if err != nil {
		return fmt.Errorf("failed to load system info: %v", err)
	}

	// 如果没有文件，直接返回
	if len(files) == 0 {
		return nil
	}

	// 更新统计数据
	stats := systemInfo.FileStat
	stats.Files += len(files)
	stats.SizeInBytes += utils.CalculateTotalSize(files)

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
	// 保存更新后的 SystemInfo
	systemInfo.FileStat = stats
	systemInfo.LastScanTime = time.Now()
	err = dbInstance.SaveSystemInfo(systemInfo)
	if err != nil {
		return fmt.Errorf("failed to save system info: %v", err)
	}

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
		var fileInfo *models.FileInfo
		fileInfo, err := dbInstance.GetFileInfo(id)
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
			previewPath := filepath.Join(c.previewFolder, filepath.Base(fileInfo.Preview))
			err = os.Remove(previewPath)
			if err != nil {
				c.logger.Warn().Err(err).Str("preview_path", previewPath).Msg("Failed to delete preview file")
			} else {
				c.logger.Debug().Str("preview_path", previewPath).Msg("Deleted preview file")
			}
		}

		// Delete from database
		err = dbInstance.DeleteFileInfos([]string{id})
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
	fileInfo, err := dbInstance.GetFileInfo(fileID)
	if err != nil {
		c.logger.Error().Err(err).Str("file_id", fileID).Msg("Failed to fetch file info")
		return nil, fmt.Errorf("failed to fetch file info: %v", err)
	}

	pviewer := previewer.NewFilePreviewer(c.previewFolder)
	// Generate preview using ClearPreview
	img, err := pviewer.GenerateClearPreview(fileInfo.Path)
	if err != nil {
		c.logger.Error().Err(err).Str("path", fileInfo.Path).Msg("Failed to generate preview")
		return nil, fmt.Errorf("failed to generate preview: %v", err)
	}

	c.logger.Info().Str("file_id", fileID).Str("path", fileInfo.Path).Msg("Successfully generated preview")
	return img, nil
}
