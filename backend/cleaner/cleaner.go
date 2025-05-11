package cleaner

import (
	"fmt"
	"github.com/rs/zerolog"
	db "goclean/db3"
	"goclean/log"
	"goclean/models"
	"goclean/previewer"
	"math"
	"os"
	"runtime"
	"sort"
	"sync"
	"time"
)

type Cleaner struct {
	logger zerolog.Logger
	db     *db.DB
}

var fileInfoResponsePool = sync.Pool{
	New: func() interface{} {
		return &models.FileInfoResponse{}
	},
}

func NewCleaner() *Cleaner {
	c := &Cleaner{
		db:     db.GetDB(),
		logger: log.Logger,
	}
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
	defer runtime.GC()

	hashMap, err := c.db.FindSameFilesByHash() // 修改：替换 FindFilesByQuery，使用新的数据库方法
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to query duplicate files")
		return nil, fmt.Errorf("failed to query duplicate files: %v", err) // 修改：更新错误信息
	}

	var groups []models.FileGroupResponse
	groupID := 1

	// 处理重复文件组
	for _, files := range hashMap {
		var infos []models.FileInfoResponse
		for _, f := range files {
			// 从对象池获取 FileInfoResponse
			info := fileInfoResponsePool.Get().(*models.FileInfoResponse)
			*info = models.FileInfoResponse{
				ID:           f.ID,
				Name:         f.Name,
				ModifiedTime: time.Unix(f.ModTime, 0).Format("2006-01-02 15:04:05"),
				Path:         f.Path,
				Preview:      f.Preview,
				Type:         f.Type,
				SizeInBytes:  f.Size,
			}
			infos = append(infos, *info)
			fileInfoResponsePool.Put(info) // 放回对象池
		}

		// 按文件大小排序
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

	// 清理内存
	hashMap = nil

	c.logger.Info().Int("duplicate_groups", len(groups)).Msg("Completed duplicate files search")
	return groups, nil
}

func (c *Cleaner) FindDeletedFiles() ([]models.FileGroupResponse, error) {
	c.logger.Info().Msg("Starting deleted files search")
	defer runtime.GC()

	// 使用新的 FindDeletedFiles 方法获取已删除文件
	deletedFiles, err := c.db.FindDeletedFiles() // 修改：替换 FindFilesByQuery，使用新的数据库方法
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to query deleted files")
		return nil, fmt.Errorf("failed to query deleted files: %v", err) // 修改：更新错误信息
	}
	if len(deletedFiles) == 0 {
		return []models.FileGroupResponse{}, nil
	}

	// 按文件类型分组
	typeMap := make(map[string][]models.FileInfo, 16)
	for _, file := range deletedFiles {
		typeMap[file.Type] = append(typeMap[file.Type], file)
	}

	var groups []models.FileGroupResponse
	groupID := 1

	for fileType, files := range typeMap {
		if len(files) == 0 {
			continue
		}

		infos := make([]models.FileInfoResponse, 0, len(files))
		for _, f := range files {
			info := fileInfoResponsePool.Get().(*models.FileInfoResponse)
			*info = models.FileInfoResponse{
				ID:           f.ID,
				Name:         f.Name,
				ModifiedTime: time.Unix(f.ModTime, 0).Format("2006-01-02 15:04:05"),
				Path:         f.Path,
				Preview:      f.Preview,
				Type:         f.Type,
				SizeInBytes:  f.Size,
			}
			infos = append(infos, *info)
			fileInfoResponsePool.Put(info)
		}

		// 按文件大小排序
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

	// 按总大小排序组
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

	// 清理内存
	for k := range typeMap {
		delete(typeMap, k)
	}
	typeMap = nil

	c.logger.Info().Int("deleted_groups", len(groups)).Msg("Completed deleted files search")
	return groups, nil
}

func (c *Cleaner) FindLargeFiles() ([]models.FileGroupResponse, error) {
	c.logger.Info().Msg("Starting large files search with size grouping")
	defer runtime.GC()

	// 使用新的 FindLargeFilesBySize 方法获取按大小分组的大文件
	groupMap, err := c.db.FindLargeFilesBySize()
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to query large files")
		return nil, fmt.Errorf("failed to query large files: %v", err) // 修改：更新错误信息
	}

	// 定义大小组顺序以确保输出一致
	sizeGroups := []string{">1TB", ">500GB", ">100GB", ">10GB", ">1GB", ">500MB", ">100MB", ">50MB"}

	var groups []models.FileGroupResponse
	for i, groupName := range sizeGroups {
		if files, exists := groupMap[groupName]; exists && len(files) > 0 {
			infos := make([]models.FileInfoResponse, 0, len(files))
			for _, f := range files {
				info := fileInfoResponsePool.Get().(*models.FileInfoResponse)
				*info = models.FileInfoResponse{
					ID:           f.ID,
					Name:         f.Name,
					ModifiedTime: time.Unix(f.ModTime, 0).Format("2006-01-02 15:04:05"),
					Path:         f.Path,
					Preview:      f.Preview,
					Type:         f.Type,
					SizeInBytes:  f.Size,
				}
				infos = append(infos, *info)
				fileInfoResponsePool.Put(info)
			}

			// 按文件大小排序
			sort.Slice(infos, func(i, j int) bool {
				return infos[i].SizeInBytes > infos[j].SizeInBytes
			})

			groups = append(groups, models.FileGroupResponse{
				ID:        i + 1,
				Name:      groupName,
				FileInfos: infos,
			})
		}
	}

	// 清理内存
	for k := range groupMap {
		delete(groupMap, k)
	}
	groupMap = nil

	c.logger.Info().Int("size_groups", len(groups)).Msg("Completed large files search")
	return groups, nil
}

func (c *Cleaner) FindSimilarImages() ([]models.FileGroupResponse, error) {
	c.logger.Info().Msg("Starting similar images search")
	defer runtime.GC()

	// 使用新的 FindSimilarFilesByIcon 方法获取相似图像
	groupsFromDB, err := c.db.FindSimilarFilesByIcon() // 修改：替换 FindFilesByQuery，使用新的数据库方法
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to query similar images")
		return nil, fmt.Errorf("failed to query similar images: %v", err) // 修改：更新错误信息
	}
	if len(groupsFromDB) == 0 {
		return []models.FileGroupResponse{}, nil
	}

	var groups []models.FileGroupResponse
	groupID := 1

	// 转换数据库返回的相似文件组
	for _, files := range groupsFromDB {
		infos := make([]models.FileInfoResponse, 0, len(files))
		for _, f := range files {
			info := fileInfoResponsePool.Get().(*models.FileInfoResponse)
			*info = models.FileInfoResponse{
				ID:           f.ID,
				Name:         f.Name,
				ModifiedTime: time.Unix(f.ModTime, 0).Format("2006-01-02 15:04:05"),
				Path:         f.Path,
				Preview:      f.Preview,
				Type:         f.Type,
				SizeInBytes:  f.Size,
			}
			infos = append(infos, *info)
			fileInfoResponsePool.Put(info)
		}

		// 按文件大小排序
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

	// 按总大小排序组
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

	// 清理内存
	groupsFromDB = nil

	c.logger.Info().Int("similar_image_groups", len(groups)).Msg("Completed similar images search")
	return groups, nil
}

func (c *Cleaner) FindFilesByType(fileType string) ([]models.FileInfoResponse, error) {
	c.logger.Info().Str("type", fileType).Msg("Starting files by type search")

	// 使用新的 FindFilesByType 方法按文件类型查询
	files, err := c.db.FindFilesByType(fileType) // 修改：替换 FindFilesByQuery，使用新的数据库方法
	if err != nil {
		c.logger.Error().Err(err).Str("type", fileType).Msg("Failed to query files by type")
		return nil, fmt.Errorf("failed to query files by type: %v", err) // 修改：更新错误信息
	}
	if len(files) == 0 {
		return []models.FileInfoResponse{}, nil
	}

	fileInfos := make([]models.FileInfoResponse, 0, len(files))
	for _, file := range files {
		info := fileInfoResponsePool.Get().(*models.FileInfoResponse)
		*info = models.FileInfoResponse{
			ID:           file.ID,
			Name:         file.Name,
			ModifiedTime: time.Unix(file.ModTime, 0).Format("2006-01-02 15:04:05"),
			Path:         file.Path,
			Preview:      file.Preview,
			Type:         file.Type,
			SizeInBytes:  file.Size,
		}
		fileInfos = append(fileInfos, *info)
		fileInfoResponsePool.Put(info)
	}

	// 按修改时间排序
	sort.Slice(fileInfos, func(i, j int) bool {
		ti, _ := time.Parse("2006-01-02", fileInfos[i].ModifiedTime)
		tj, _ := time.Parse("2006-01-02", fileInfos[j].ModifiedTime)
		return ti.After(tj)
	})

	c.logger.Info().Int("file_count", len(fileInfos)).Str("type", fileType).Msg("Completed files by type search")
	return fileInfos, nil
}

// MarkFilesForDeletion 标记文件为已删除
func (c *Cleaner) MarkFilesForDeletion(ids []uint32) error {
	c.logger.Info().Int("file_count", len(ids)).Msg("Starting mark files for deletion")
	defer runtime.GC()

	// 批量标记文件为已删除
	err := c.db.DeleteFileByIDs(ids)
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to mark files for deletion")
		return err
	}

	// 获取受影响的文件以更新统计信息
	affectedFiles := make([]*models.FileInfo, 0, len(ids))
	for i := 0; i < len(ids); i++ {
		file, err := c.db.FindFileByID(ids[i])
		if err != nil {
			c.logger.Warn().Err(err).Uint32("id", ids[i]).Msg("Failed to retrieve file for stats")
			continue
		}
		if file.IsDelete { // 只记录成功标记为删除的文件
			c.logger.Info().Uint32("id", file.ID).Str("path", file.Path).Msg("Marked file for deletion")
			affectedFiles = append(affectedFiles, file)
		}
	}

	// 更新统计信息
	err = c.updateStatsAfterDeletion(affectedFiles)
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to update stats after marking files for deletion")
	}

	// 清理内存
	affectedFiles = nil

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
	stats.SizeInBytes -= calculateTotalSize(files)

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
func (c *Cleaner) RestoreFiles(ids []uint32) error {
	c.logger.Info().Int("file_count", len(ids)).Msg("Starting restore files operation")
	defer runtime.GC()

	// 批量恢复文件
	err := c.db.RestoreFileByIDs(ids)
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to restore files")
		return err
	}

	// 获取受影响的文件以更新统计信息
	affectedFiles := make([]*models.FileInfo, 0, len(ids))
	for i := 0; i < len(ids); i++ {
		file, err := c.db.FindFileByID(ids[i])
		if err != nil {
			c.logger.Warn().Err(err).Uint32("id", ids[i]).Msg("Failed to retrieve file for stats")
			continue
		}
		if !file.IsDelete { // 只记录成功恢复的文件
			c.logger.Info().Uint32("id", file.ID).Str("path", file.Path).Msg("File restored")
			affectedFiles = append(affectedFiles, file)
		}
	}

	// 更新统计信息
	err = c.updateStatsAfterRestore(affectedFiles)
	if err != nil {
		c.logger.Error().Err(err).Msg("Failed to update stats after restoring files")
	}

	// 清理内存
	affectedFiles = nil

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
	stats.SizeInBytes += calculateTotalSize(files)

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
func (c *Cleaner) DeleteFilesFromSystem(ids []uint32) error {
	c.logger.Info().Int("file_count", len(ids)).Msg("Starting permanent file deletion")

	for _, id := range ids {
		// Fetch the file record
		var fileInfo *models.FileInfo
		fileInfo, err := c.db.FindFileByID(id)
		if err != nil {
			c.logger.Error().Err(err).Uint32("id", id).Msg("Failed to find file")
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
		err = c.db.DeleteFileInfos([]uint32{id})
		if err != nil {
			c.logger.Error().Err(err).Uint32("id", id).Msg("Failed to delete file record from database")
		} else {
			c.logger.Info().Uint32("id", id).Str("path", fileInfo.Path).Msg("Deleted file from database")
		}
	}

	runtime.GC()

	c.logger.Info().Msg("Completed permanent file deletion")
	return nil
}

// GenerateMiniPreviewByID generates a mini preview for a file by its ID
func (c *Cleaner) GenerateMiniPreviewByID(fileID uint32) (previewer.PreviewType, []byte, error) {
	c.logger.Debug().Uint32("file_id", fileID).Msg("Generating mini preview")

	// Retrieve file info from database
	fileInfo, err := c.db.FindFileByID(fileID)
	if err != nil {
		c.logger.Error().Err(err).Uint32("file_id", fileID).Msg("File not found in database")
		return "", nil, fmt.Errorf("file not found: %v", err)
	}

	// Check if mini preview already exists
	if len(fileInfo.Preview.MiniPreview) > 0 {
		c.logger.Debug().Uint32("file_id", fileID).Msg("Returning existing mini preview")
		return previewer.PreviewType(fileInfo.Preview.Type), fileInfo.Preview.MiniPreview, nil
	}

	// Generate new mini preview
	previewType, previewData, err := previewer.GenerateMiniPreview(fileInfo.Path)
	if err != nil {
		c.logger.Error().Err(err).Uint32("file_id", fileID).Msg("Failed to generate mini preview")
		return "", nil, fmt.Errorf("failed to generate mini preview: %v", err)
	}

	// Update preview in database
	fileInfo.Preview.Type = string(previewType)
	fileInfo.Preview.MiniPreview = previewData
	if previewType == previewer.Text {
		fileInfo.Preview.FullPreview = previewData
	}

	if err = c.db.UpdateFilePreview(fileID, &fileInfo.Preview); err != nil {
		c.logger.Error().Err(err).Uint32("file_id", fileID).Msg("Failed to update mini preview in database")
	}

	c.logger.Info().Uint32("file_id", fileID).Msg("Generated and saved mini preview")
	return previewType, previewData, nil
}

// GenerateFullPreviewByID generates a full preview for a file by its ID
func (c *Cleaner) GenerateFullPreviewByID(fileID uint32) (previewer.PreviewType, []byte, error) {
	c.logger.Debug().Uint32("file_id", fileID).Msg("Generating full preview")

	// Retrieve file info from database
	fileInfo, err := c.db.FindFileByID(fileID)
	if err != nil {
		c.logger.Error().Err(err).Uint32("file_id", fileID).Msg("File not found in database")
		return "", nil, fmt.Errorf("file not found: %v", err)
	}

	// Check if full preview already exists
	if len(fileInfo.Preview.FullPreview) > 0 {
		c.logger.Debug().Uint32("file_id", fileID).Msg("Returning existing full preview")
		return previewer.PreviewType(fileInfo.Preview.Type), fileInfo.Preview.FullPreview, nil
	}

	// Generate new full preview
	previewType, previewData, err := previewer.GenerateFullPreview(fileInfo.Path)
	if err != nil {
		c.logger.Error().Err(err).Uint32("file_id", fileID).Msg("Failed to generate full preview")
		return "", nil, fmt.Errorf("failed to generate full preview: %v", err)
	}

	// Update preview in database
	fileInfo.Preview.Type = string(previewType)
	fileInfo.Preview.FullPreview = previewData
	if previewType == previewer.Text {
		fileInfo.Preview.MiniPreview = previewData
	}

	if err = c.db.UpdateFilePreview(fileID, &fileInfo.Preview); err != nil {
		c.logger.Error().Err(err).Uint32("file_id", fileID).Msg("Failed to update full preview in database")
	}

	c.logger.Info().Uint32("file_id", fileID).Msg("Generated and saved full preview")
	return previewType, previewData, nil
}

func calculateTotalSize(files []*models.FileInfo) int64 {
	var total int64
	for _, file := range files {
		total += file.Size
	}
	return total
}
