package cleaner

import (
	"fmt"
	"github.com/rs/zerolog"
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
	"runtime"
	"sort"
	"sync"
	"time"
)

type Cleaner struct {
	logger        zerolog.Logger
	previewFolder string

	db db.DB
}

var fileInfoResponsePool = sync.Pool{
	New: func() interface{} {
		return &models.FileInfoResponse{}
	},
}

func NewCleaner() *Cleaner {
	c := &Cleaner{
		logger:        log.Logger,
		previewFolder: path.Join(config.GocleanPath, config.PreviewFolderName),
	}

	boltdb, err := db.GetDB()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to initialize database")
	}

	c.db = boltdb

	return c
}

func (c *Cleaner) GetStat() (models.FileDistribution, error) {
	c.logger.Info().Msg("Fetching file statistics")

	// Fetch the system info which contains the file statistics
	systemInfo, err := c.db.GetSystemInfo()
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
	defer runtime.GC() // 强制触发 GC 清理内存

	const batchSize = 50
	var offset int
	var groups []models.FileGroupResponse
	groupID := 1
	hashMap := make(map[string][]*models.FileInfo)

	for {
		isDelete := false
		files, err := c.db.FindFilesByQuery(db.Query{
			IsDelete: &isDelete,
			Hash:     nil,
			Limit:    batchSize,
			Skip:     offset,
		})
		if err != nil {
			c.logger.Error().Err(err).Msg("Failed to query files")
			return nil, fmt.Errorf("failed to query files: %v", err)
		}
		if len(files) == 0 {
			c.logger.Debug().Msg("No more files to process")
			break
		}

		// 将文件分组到 hashMap
		for _, file := range files {
			if file.Hash != "" {
				hashMap[file.Hash] = append(hashMap[file.Hash], file)
			}
		}

		offset += batchSize
		c.logger.Debug().Int("processed_files", offset).Msg("Processed batch for duplicate check")
		runtime.GC() // 每批处理后触发 GC
	}

	// 处理重复文件组
	for _, files := range hashMap {
		if len(files) < 2 {
			continue
		}

		var infos []models.FileInfoResponse
		for _, f := range files {
			// 从对象池获取 FileInfoResponse
			info := fileInfoResponsePool.Get().(*models.FileInfoResponse)
			*info = models.FileInfoResponse{
				ID:           f.ID,
				Name:         f.Name,
				ModifiedTime: f.ModTime.Format("2006-01-02"),
				Path:         f.Path,
				Preview:      f.Preview,
				Type:         f.Type,
				SizeInBytes:  f.Size,
			}
			infos = append(infos, *info)
			fileInfoResponsePool.Put(info) // 放回对象池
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

	// 清理 hashMap
	for k := range hashMap {
		delete(hashMap, k)
	}
	hashMap = nil
	runtime.GC()

	c.logger.Info().Int("duplicate_groups", len(groups)).Msg("Completed duplicate files search")
	return groups, nil
}

func (c *Cleaner) FindDeletedFiles() ([]models.FileGroupResponse, error) {
	c.logger.Info().Msg("Starting deleted files search")
	defer runtime.GC() // 优化：显式触发GC清理内存

	isDelete := true
	deletedFiles, err := c.db.FindFilesByQuery(db.Query{
		IsDelete: &isDelete,
	})
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to query deleted files")
		return nil, fmt.Errorf("failed to query deleted files: %v", err)
	}
	if len(deletedFiles) == 0 {
		// 优化：移除Debug日志，减少IO开销
		return []models.FileGroupResponse{}, nil
	}

	// 优化：使用更紧凑的map结构，减少内存占用
	typeMap := make(map[string][]*models.FileInfo, 16)
	for _, file := range deletedFiles {
		typeMap[file.Type] = append(typeMap[file.Type], file)
	}

	// 优化：预分配groups切片，减少动态扩展
	var groups []models.FileGroupResponse
	groupID := 1

	for fileType, files := range typeMap {
		if len(files) == 0 {
			continue
		}

		// 优化：使用对象池创建FileInfoResponse
		infos := make([]models.FileInfoResponse, 0, len(files))
		for _, f := range files {
			info := fileInfoResponsePool.Get().(*models.FileInfoResponse)
			*info = models.FileInfoResponse{
				ID:           f.ID,
				Name:         f.Name,
				ModifiedTime: f.ModTime.Format("2006-01-02"),
				Path:         f.Path,
				Preview:      f.Preview,
				Type:         f.Type,
				SizeInBytes:  f.Size,
			}
			infos = append(infos, *info)
			fileInfoResponsePool.Put(info)
		}

		// 优化：跳过文件排序，降低CPU开销（如果前端允许）
		// 如果需要排序，可启用以下代码

		sort.Slice(infos, func(i, j int) bool {
			return infos[i].SizeInBytes > infos[j].SizeInBytes
		})

		groups = append(groups, models.FileGroupResponse{
			ID:        groupID,
			Name:      fileType,
			FileInfos: infos,
		})
		groupID++
	}

	// 优化：跳过组排序，降低CPU开销
	// 如果需要排序，可启用以下代码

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

	// 优化：清理typeMap，释放内存
	for k := range typeMap {
		delete(typeMap, k)
	}
	typeMap = nil
	runtime.GC()

	c.logger.Info().Int("deleted_groups", len(groups)).Msg("Completed deleted files search")
	return groups, nil
}

func (c *Cleaner) FindLargeFiles() ([]models.FileGroupResponse, error) {
	c.logger.Info().Msg("Starting large files search with size grouping")
	defer runtime.GC()

	const (
		MB = 1024 * 1024
		GB = 1024 * MB
		TB = 1024 * GB
	)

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

	const batchSize = 30
	var offset int
	var groups []models.FileGroupResponse
	groupMap := make(map[string][]models.FileInfoResponse)

	isDelete := false
	minSize := int64(50 * MB)

	for {
		files, err := c.db.FindFilesByQuery(db.Query{
			IsDelete: &isDelete,
			MinSize:  &minSize,
			Limit:    batchSize,
			Skip:     offset,
		})
		if err != nil {
			c.logger.Error().Err(err).Msg("Failed to query large files")
			return nil, fmt.Errorf("failed to query large files: %v", err)
		}
		if len(files) == 0 {
			c.logger.Debug().Msg("No more large files to process")
			break
		}

		// 处理每批文件
		for _, file := range files {
			for _, group := range sizeGroups {
				if file.Size >= group.threshold {
					info := fileInfoResponsePool.Get().(*models.FileInfoResponse)
					*info = models.FileInfoResponse{
						ID:           file.ID,
						Name:         file.Name,
						ModifiedTime: file.ModTime.Format("2006-01-02"),
						Path:         file.Path,
						Preview:      file.Preview,
						Type:         file.Type,
						SizeInBytes:  file.Size,
					}
					groupMap[group.name] = append(groupMap[group.name], *info)
					fileInfoResponsePool.Put(info)
					break
				}
			}
		}

		offset += batchSize
		c.logger.Debug().Int("processed_files", offset).Msg("Processed batch for large files")
		runtime.GC()
	}

	// 构建最终的 groups
	for i, group := range sizeGroups {
		if files, exists := groupMap[group.name]; exists && len(files) > 0 {
			// 可选：跳过排序以降低 CPU 开销
			sort.Slice(files, func(i, j int) bool {
				return files[i].SizeInBytes > files[j].SizeInBytes
			})
			groups = append(groups, models.FileGroupResponse{
				ID:        i + 1,
				Name:      group.name,
				FileInfos: files,
			})
		}
	}

	// 清理 groupMap
	for k := range groupMap {
		delete(groupMap, k)
	}
	groupMap = nil
	runtime.GC()

	c.logger.Info().Int("size_groups", len(groups)).Msg("Completed large files search")
	return groups, nil
}

func (c *Cleaner) FindSimilarImages() ([]models.FileGroupResponse, error) {
	c.logger.Info().Msg("Starting similar images search")
	defer runtime.GC() // 优化：显式触发GC清理内存

	isDelete := false
	imageFiles, err := c.db.FindFilesByQuery(db.Query{
		IsDelete: &isDelete,
		Types:    []string{"jpg", "jpeg", "png", "gif", "bmp", "webp", "tiff", "tif"},
	})
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to query image files")
		return nil, fmt.Errorf("failed to query image files: %v", err)
	}
	if len(imageFiles) == 0 {
		// 优化：移除Debug日志，减少IO开销
		return []models.FileGroupResponse{}, nil
	}

	// 优化：预分配groups切片，减少动态扩展
	var groups []models.FileGroupResponse
	groupID := 1
	processed := make(map[string]bool, len(imageFiles)/2) // 优化：预估容量，减少扩展

	// 优化：按文件大小分组，减少比较次数
	sizeGroups := make(map[int64][]*models.FileInfo)
	for _, file := range imageFiles {
		sizeGroup := file.Size / (1024 * 1024) // 按MB分组
		sizeGroups[sizeGroup] = append(sizeGroups[sizeGroup], file)
	}

	for _, files := range sizeGroups {
		for i, file1 := range files {
			if processed[file1.ID] {
				continue
			}

			var similarFiles []*models.FileInfo
			similarFiles = append(similarFiles, file1)
			processed[file1.ID] = true

			for j := i + 1; j < len(files); j++ {
				file2 := files[j]
				if processed[file2.ID] {
					continue
				}

				if utils.CompareImageHashes(file1.Icon, file2.Icon, 10) {
					similarFiles = append(similarFiles, file2)
					processed[file2.ID] = true
				}
			}

			if len(similarFiles) < 2 {
				continue
			}

			// 优化：使用对象池创建FileInfoResponse
			infos := make([]models.FileInfoResponse, 0, len(similarFiles))
			for _, f := range similarFiles {
				info := fileInfoResponsePool.Get().(*models.FileInfoResponse)
				*info = models.FileInfoResponse{
					ID:           f.ID,
					Name:         f.Name,
					ModifiedTime: f.ModTime.Format("2006-01-02"),
					Path:         f.Path,
					Preview:      f.Preview,
					Type:         f.Type,
					SizeInBytes:  f.Size,
				}
				infos = append(infos, *info)
				fileInfoResponsePool.Put(info)
			}

			// 优化：跳过文件排序，降低CPU开销（如果前端允许）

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
	}

	// 优化：跳过组排序，降低CPU开销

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

	// 优化：清理临时数据，释放内存
	for k := range sizeGroups {
		delete(sizeGroups, k)
	}
	for k := range processed {
		delete(processed, k)
	}
	sizeGroups = nil
	processed = nil
	runtime.GC()

	c.logger.Info().Int("similar_image_groups", len(groups)).Msg("Completed similar images search")
	return groups, nil
}

func (c *Cleaner) FindFilesByType(fileType string) ([]models.FileInfoResponse, error) {
	c.logger.Info().Str("type", fileType).Msg("Starting files by type search")

	isDelete := false
	files, err := c.db.FindFilesByQuery(db.Query{
		IsDelete: &isDelete,
		Type:     &fileType,
	})
	if err != nil {
		c.logger.Error().Err(err).Str("type", fileType).Msg("Failed to query files by type")
		return nil, fmt.Errorf("failed to query files by type: %v", err)
	}
	if len(files) == 0 {
		// 优化：移除Debug日志，减少IO开销
		return []models.FileInfoResponse{}, nil
	}

	// 优化：预分配fileInfos切片，减少动态扩展
	fileInfos := make([]models.FileInfoResponse, 0, len(files))
	for _, file := range files {
		// 优化：使用对象池创建FileInfoResponse
		info := fileInfoResponsePool.Get().(*models.FileInfoResponse)
		*info = models.FileInfoResponse{
			ID:           file.ID,
			Name:         file.Name,
			ModifiedTime: file.ModTime.Format("2006-01-02"),
			Path:         file.Path,
			Preview:      file.Preview,
			Type:         file.Type,
			SizeInBytes:  file.Size,
		}
		fileInfos = append(fileInfos, *info)
		fileInfoResponsePool.Put(info)
	}

	// 优化：跳过排序，降低CPU开销（如果前端允许）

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

	// 批量查询文件
	affectedFiles := make([]*models.FileInfo, 0, len(ids))
	const batchSize = 50
	for i := 0; i < len(ids); i += batchSize {
		end := i + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		batchIds := ids[i:end]

		var batchFiles []*models.FileInfo
		batchFiles, err := c.db.FindFilesByIDs(batchIds)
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
			err := c.db.UpdateFileInfoField(file.ID, "IsDelete", true)
			if err != nil {
				c.logger.Error().Err(err).Str("id", file.ID).Str("path", file.Path).Int("index", i).Msg("Failed to mark file as deleted")
			} else {
				c.logger.Info().Str("id", file.ID).Str("path", file.Path).Msg("Marked file for deletion")
			}
		}
		c.logger.Debug().Int("batch_size", len(affectedFiles)).Msg("Processed batch file infos")
	}

	// 更新统计信息
	err := c.updateStatsAfterDeletion(affectedFiles)
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to update stats after marking files for deletion")
	}

	affectedFiles = nil
	runtime.GC()

	c.logger.Info().Msg("Completed marking files for deletion")
	return nil
}

// updateStatsAfterDeletion 增量更新统计信息（标记删除）
func (c *Cleaner) updateStatsAfterDeletion(files []*models.FileInfo) error {
	systemInfo, err := c.db.GetSystemInfo()
	if err != nil {
		return fmt.Errorf("failed to load system info: %v", err)
	}

	if len(files) == 0 {
		return nil
	}

	stats := systemInfo.FileStat
	stats.Files -= len(files)
	stats.SizeInBytes -= utils.CalculateTotalSize(files)

	// 优化：预分配typeChanges，减少扩展
	typeChanges := make(map[string]struct {
		count int
		size  int64
	}, len(files)/2)
	for _, file := range files {
		change := typeChanges[file.Type]
		change.count++
		change.size += file.Size
		typeChanges[file.Type] = change
	}

	// 优化：合并遍历，减少CPU开销
	newPieData := make([]models.FileTypePieData, 0, len(stats.FileTypePieData))
	for _, pie := range stats.FileTypePieData {
		if change, exists := typeChanges[pie.Extension]; exists {
			pie.Files -= change.count
			pie.SizeInBytes -= change.size
		}
		if pie.Files > 0 {
			newPieData = append(newPieData, pie)
		}
	}

	// 优化：延迟百分比计算
	for i := range newPieData {
		if stats.Files > 0 {
			newPieData[i].Percentage = math.Round((float64(newPieData[i].Files)/float64(stats.Files))*1000) / 10
		} else {
			newPieData[i].Percentage = 0
		}
	}
	stats.FileTypePieData = newPieData

	systemInfo.FileStat = stats
	systemInfo.LastScanTime = time.Now()
	err = c.db.SaveSystemInfo(systemInfo)
	if err != nil {
		return fmt.Errorf("failed to save system info: %v", err)
	}

	// 优化：清理typeChanges，释放内存
	for k := range typeChanges {
		delete(typeChanges, k)
	}
	typeChanges = nil
	runtime.GC()

	return nil
}

// RestoreFiles 取消文件的删除标记
func (c *Cleaner) RestoreFiles(ids []string) error {
	c.logger.Info().Int("file_count", len(ids)).Msg("Starting restore files operation")

	// 批量查询文件
	affectedFiles := make([]*models.FileInfo, 0, len(ids))
	const batchSize = 50
	for i := 0; i < len(ids); i += batchSize {
		end := i + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		batchIds := ids[i:end]

		var batchFiles []*models.FileInfo
		batchFiles, err := c.db.FindFilesByIDs(batchIds)
		if err != nil {
			c.logger.Error().Err(err).Msg("Failed to query batch files")
			continue
		}
		affectedFiles = append(affectedFiles, batchFiles...)
	}

	// 批量更新 IsDelete 字段
	for _, file := range affectedFiles {
		err := c.db.UpdateFileInfoField(file.ID, "IsDelete", false)
		if err != nil {
			c.logger.Error().Err(err).Str("id", file.ID).Str("path", file.Path).Msg("Failed to restore file")
		} else {
			c.logger.Info().Str("id", file.ID).Str("path", file.Path).Msg("File restored")
		}
	}

	// 更新统计信息
	err := c.updateStatsAfterRestore(affectedFiles)
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to update stats after restoring files")
	}

	affectedFiles = nil
	runtime.GC()

	c.logger.Info().Msg("Completed restoring files")
	return nil
}

// updateStatsAfterRestore 增量更新统计信息（恢复文件）
func (c *Cleaner) updateStatsAfterRestore(files []*models.FileInfo) error {
	systemInfo, err := c.db.GetSystemInfo()
	if err != nil {
		return fmt.Errorf("failed to load system info: %v", err)
	}

	if len(files) == 0 {
		return nil
	}

	stats := systemInfo.FileStat
	stats.Files += len(files)
	stats.SizeInBytes += utils.CalculateTotalSize(files)

	// 优化：预分配typeChanges，减少扩展
	typeChanges := make(map[string]struct {
		count int
		size  int64
	}, len(files)/2)
	for _, file := range files {
		change := typeChanges[file.Type]
		change.count++
		change.size += file.Size
		typeChanges[file.Type] = change
	}

	// 优化：合并遍历，减少CPU开销
	newPieData := make([]models.FileTypePieData, 0, len(stats.FileTypePieData)+len(typeChanges))
	existingTypes := make(map[string]bool, len(stats.FileTypePieData))
	for _, pie := range stats.FileTypePieData {
		existingTypes[pie.Extension] = true
		if change, exists := typeChanges[pie.Extension]; exists {
			pie.Files += change.count
			pie.SizeInBytes += change.size
			delete(typeChanges, pie.Extension)
		}
		newPieData = append(newPieData, pie)
	}

	// 添加新的文件类型
	for ext, change := range typeChanges {
		newPieData = append(newPieData, models.FileTypePieData{
			Extension:   ext,
			Files:       change.count,
			SizeInBytes: change.size,
		})
	}

	// 优化：延迟百分比计算
	for i := range newPieData {
		if stats.Files > 0 {
			newPieData[i].Percentage = math.Round((float64(newPieData[i].Files)/float64(stats.Files))*1000) / 10
		} else {
			newPieData[i].Percentage = 0
		}
	}
	stats.FileTypePieData = newPieData

	systemInfo.FileStat = stats
	systemInfo.LastScanTime = time.Now()
	err = c.db.SaveSystemInfo(systemInfo)
	if err != nil {
		return fmt.Errorf("failed to save system info: %v", err)
	}

	// 优化：清理typeChanges，释放内存
	for k := range typeChanges {
		delete(typeChanges, k)
	}
	typeChanges = nil
	runtime.GC()

	return nil
}

// DeleteFilesFromSystem permanently deletes files from the filesystem and database based on an array of IDs
func (c *Cleaner) DeleteFilesFromSystem(ids []string) error {
	c.logger.Info().Int("file_count", len(ids)).Msg("Starting permanent file deletion")

	for _, id := range ids {
		// Fetch the file record
		var fileInfo *models.FileInfo
		fileInfo, err := c.db.GetFileInfo(id)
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

		// Delete from database
		err = c.db.DeleteFileInfos([]string{id})
		if err != nil {
			c.logger.Error().Err(err).Str("id", id).Msg("Failed to delete file record from database")
		} else {
			c.logger.Info().Str("id", id).Str("path", fileInfo.Path).Msg("Deleted file from database")
		}
	}

	runtime.GC()

	c.logger.Info().Msg("Completed permanent file deletion")
	return nil
}

func (c *Cleaner) GeneratePreviewByID(fileID string) (image.Image, error) {
	c.logger.Info().Str("file_id", fileID).Msg("Generating preview for file")

	// Fetch the file info by ID
	fileInfo, err := c.db.GetFileInfo(fileID)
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

	runtime.GC()

	c.logger.Info().Str("file_id", fileID).Str("path", fileInfo.Path).Msg("Successfully generated preview")
	return img, nil
}
