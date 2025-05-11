package api

import (
	"embed"
	"fmt"
	"github.com/gofiber/fiber/v3"
	"goclean/cleaner"
	"goclean/log"
	"goclean/previewer"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
)

// API 封装了与清理器交互的HTTP API
type API struct {
	app     *fiber.App
	cleaner *cleaner.Cleaner
	scanner *cleaner.Scanner
	assets  embed.FS // 嵌入资源字段
}

// NewAPI 创建一个新的API实例
func NewAPI(rootDir string, assets embed.FS) *API {
	log.Info().Str("rootDir", rootDir).Msg("Creating new API instance")
	app := fiber.New()
	api := &API{
		app:     app,
		cleaner: cleaner.NewCleaner(),
		scanner: cleaner.NewScanner(rootDir),
		assets:  assets,
	}

	// 设置API路由
	api.setupRoutes()

	// 设置前端文件服务
	api.setupStaticFiles()

	log.Debug().Msg("API routes configured")
	return api
}

// setupStaticFiles 设置前端静态文件服务
func (a *API) setupStaticFiles() {
	log.Debug().Msg("Setting up static file serving")

	// 从embed.FS创建子文件系统，指向build目录
	buildFS, err := fs.Sub(a.assets, "web/dist")
	if err != nil {
		log.Error().Err(err).Msg("Failed to create sub filesystem for frontend files")
		return
	}

	// 对所有非API请求提供前端文件服务
	a.app.Use("/", func(c fiber.Ctx) error {
		path := c.Path()

		// 如果是API请求，跳过静态文件处理
		if strings.HasPrefix(path, "/api") {
			return c.Next()
		}

		// 去掉前导斜杠
		fsPath := strings.TrimPrefix(path, "/")
		if fsPath == "" {
			fsPath = "index.html"
		}

		// 检查请求的文件是否存在
		fileInfo, err := fs.Stat(buildFS, fsPath)

		// 如果找不到文件或是目录请求，返回index.html
		if err != nil || fileInfo.IsDir() {
			return serveFileContent(c, buildFS, "index.html")
		}

		// 提供实际的文件内容
		return serveFileContent(c, buildFS, fsPath)
	})

	log.Debug().Msg("Static file serving setup completed")
}

// serveFileContent 从嵌入的文件系统提供单个文件内容
func serveFileContent(c fiber.Ctx, buildFS fs.FS, fsPath string) error {
	file, err := buildFS.Open(fsPath)
	if err != nil {
		log.Error().Err(err).Str("path", fsPath).Msg("Failed to open file")
		return c.Status(fiber.StatusNotFound).SendString("File not found")
	}
	defer file.Close()

	content, err := fs.ReadFile(buildFS, fsPath)
	if err != nil {
		log.Error().Err(err).Str("path", fsPath).Msg("Failed to read file")
		return c.Status(fiber.StatusInternalServerError).SendString("Error reading file")
	}

	// 根据文件扩展名设置 Content-Type
	ext := filepath.Ext(fsPath)
	contentType := "application/octet-stream"
	switch ext {
	case ".html":
		contentType = "text/html"
	case ".css":
		contentType = "text/css"
	case ".js":
		contentType = "application/javascript"
	case ".svg":
		contentType = "image/svg+xml"
	}

	c.Set("Content-Type", contentType)
	return c.Send(content)
}

// setupRoutes 设置所有API端点
func (a *API) setupRoutes() {
	log.Debug().Msg("Setting up API routes")

	// 状态端点
	a.app.Get("/api/scan-status", a.getScanStatus)
	a.app.Get("/api/stats", a.getStats)

	// 文件操作端点
	a.app.Get("/api/same-files", a.getSameFiles)
	a.app.Get("/api/large-files", a.getLargeFiles)
	a.app.Get("/api/similar-images", a.getSimilarImages)
	a.app.Get("/api/deleted-files", a.getDeletedFiles)
	a.app.Get("/api/mini-preview/:fileID", a.getFileMiniPreview)
	a.app.Get("/api/full-preview/:fileID", a.getFileFullPreview)
	a.app.Post("/api/files-by-type", a.getFilesByType)

	// 删除操作端点
	a.app.Post("/api/mark-for-deletion", a.markForDeletion)
	a.app.Post("/api/restore-files", a.restoreFiles)
	a.app.Post("/api/delete-files", a.deleteFiles)

	// 扫描操作
	a.app.Post("/api/scan", a.startScan)

	log.Debug().Msg("API routes setup completed")
}

// Start 启动API服务器
func (a *API) Start(port string) error {
	log.Info().Str("port", port).Msg("Starting API server")

	// 确保端口格式为 ":port"
	addr := ":" + port
	if err := a.app.Listen(addr); err != nil {
		return fmt.Errorf("failed to listen: %w", err)
	}
	return nil
}

// getFileMiniPreview 获取文件的迷你预览
func (a *API) getFileMiniPreview(c fiber.Ctx) error {
	log.Debug().Msg("Processing mini preview request")

	fileID := c.Params("fileID")
	if fileID == "" {
		log.Error().Msg("No file ID provided")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "File ID is required",
		})
	}

	id, err := strconv.ParseUint(fileID, 10, 32)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid file ID format",
		})
	}

	// Generate mini preview using Cleaner
	previewType, previewData, err := a.cleaner.GenerateMiniPreviewByID(uint32(id))
	if err != nil {
		log.Error().Err(err).Str("file_id", fileID).Msg("Failed to generate mini preview")
		if err.Error() == "file not found" {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "File not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to generate mini preview",
		})
	}

	// Return response based on preview type
	switch previewType {
	case previewer.Image:
		contentType := "image/jpeg" // Default to JPEG as it's the common format for previews
		log.Info().Str("file_id", fileID).Msg("Returning mini image preview")
		c.Set("Content-Type", contentType)
		return c.Send(previewData)

	case previewer.Text:
		log.Info().Str("file_id", fileID).Msg("Returning mini text preview")
		c.Set("Content-Type", "text/plain")
		return c.Send(previewData)

	default:
		log.Error().Str("file_id", fileID).Str("type", string(previewType)).Msg("Unsupported preview type")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Unsupported preview type",
		})
	}
}

// getFileFullPreview 获取文件的清晰预览
func (a *API) getFileFullPreview(c fiber.Ctx) error {
	log.Debug().Msg("Processing full preview request")

	fileID := c.Params("fileID")
	if fileID == "" {
		log.Error().Msg("No file ID provided")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "File ID is required",
		})
	}

	id, err := strconv.ParseUint(fileID, 10, 32)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid file ID format",
		})
	}

	// Generate full preview using Cleaner
	previewType, previewData, err := a.cleaner.GenerateFullPreviewByID(uint32(id))
	if err != nil {
		log.Error().Err(err).Str("file_id", fileID).Msg("Failed to generate full preview")
		if err.Error() == "file not found" {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "File not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to generate full preview",
		})
	}

	// Return response based on preview type
	switch previewType {
	case previewer.Image:
		contentType := "image/jpeg" // Default to JPEG as it's the common format for previews
		log.Info().Str("file_id", fileID).Msg("Returning full image preview")
		c.Set("Content-Type", contentType)
		return c.Send(previewData)

	case previewer.Text:
		log.Info().Str("file_id", fileID).Msg("Returning full text preview")
		c.Set("Content-Type", "text/plain")
		return c.Send(previewData)

	default:
		log.Error().Str("file_id", fileID).Str("type", string(previewType)).Msg("Unsupported preview type")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Unsupported preview type",
		})
	}
}

// getScanStatus 获取当前扫描进度
func (a *API) getScanStatus(c fiber.Ctx) error {
	log.Debug().Msg("Getting scan status")

	progress := a.scanner.GetScanProgress()

	log.Debug().
		Int64("totalFiles", progress.Total).
		Int64("processed", progress.Processed).
		Str("currentFile", progress.CurrentFile).
		Bool("isScanning", a.scanner.IsScanning()).
		Msg("Retrieved scan status")

	// Wrap the progress data in an array to match getFilesByType format
	data := []interface{}{
		fiber.Map{
			"scanning":      a.scanner.IsScanning(),
			"totalFiles":    progress.Total,
			"processed":     progress.Processed,
			"currentFile":   progress.CurrentFile,
			"startTime":     progress.StartTime,
			"estimatedTime": progress.EstimatedTime.Seconds(),
		},
	}

	return c.JSON(fiber.Map{
		"data":  data,
		"error": "",
	})
}

// getStats 获取文件统计信息
func (a *API) getStats(c fiber.Ctx) error {
	log.Debug().Msg("Getting file statistics")

	stats, err := a.cleaner.GetStat()
	if err != nil {
		log.Error().Err(err).Msg("Failed to get file statistics")

		if err.Error() == "system info not found" {
			return c.JSON(fiber.Map{
				"data":  []interface{}{},
				"error": "",
			})
		} else {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"data":  []interface{}{},
				"error": err.Error(),
			})
		}
	}

	log.Debug().
		Int("totalFiles", stats.Files).
		Int64("totalSize", stats.SizeInBytes).
		Msg("Retrieved file statistics")

	// Wrap the stats data in an array to match getFilesByType format
	data := []interface{}{
		stats,
	}

	return c.JSON(fiber.Map{
		"data":  data,
		"error": "",
	})
}

// restoreFiles 取消文件的删除标记
func (a *API) restoreFiles(c fiber.Ctx) error {
	log.Debug().Msg("Processing restore files request")
	var req struct {
		FileIDs []uint32 `json:"fileIds"`
	}
	if err := c.Bind().Body(&req); err != nil {
		log.Error().Err(err).Msg("Invalid request format for restoring files")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request format",
		})
	}
	log.Debug().Interface("fileIds", req.FileIDs).Msg("Restoring files")
	if err := a.cleaner.RestoreFiles(req.FileIDs); err != nil {
		log.Error().Err(err).Interface("fileIds", req.FileIDs).Msg("Failed to restore files")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": err.Error(),
		})
	}
	log.Info().Int("count", len(req.FileIDs)).Msg("Files restored")
	return c.JSON(fiber.Map{
		"success": true,
		"message": "Files restored successfully",
	})
}

// getFilesByType 获取指定类型的文件
func (a *API) getFilesByType(c fiber.Ctx) error {
	log.Debug().Msg("Finding files by type")

	var req struct {
		FileType string `json:"fileType"`
	}

	if err := c.Bind().Body(&req); err != nil {
		log.Error().Err(err).Msg("Invalid request format for getting files by type")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"data":  []interface{}{},
			"error": "Invalid request format",
		})
	}

	log.Debug().Str("fileType", req.FileType).Msg("Searching for files with type")

	files, err := a.cleaner.FindFilesByType(req.FileType)
	if err != nil {
		log.Error().Err(err).Str("fileType", req.FileType).Msg("Error finding files by type")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"data":  []interface{}{},
			"error": err.Error(),
		})
	}

	log.Info().Int("count", len(files)).Str("fileType", req.FileType).Msg("Found files by type")

	if len(files) == 0 {
		return c.JSON(fiber.Map{
			"data":  []interface{}{},
			"error": "",
		})
	}

	return c.JSON(fiber.Map{
		"data":  files,
		"error": "",
	})
}

// getSameFiles 获取重复文件
func (a *API) getSameFiles(c fiber.Ctx) error {
	log.Debug().Msg("Finding duplicate files")

	duplicates, err := a.cleaner.FindSameFiles()
	if err != nil {
		log.Error().Err(err).Msg("Error finding duplicate files")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"data":  []interface{}{},
			"error": err.Error(),
		})
	}

	log.Info().Int("count", len(duplicates)).Msg("Found duplicate files")

	if len(duplicates) == 0 {
		return c.JSON(fiber.Map{
			"data":  []interface{}{},
			"error": "",
		})
	}

	return c.JSON(fiber.Map{
		"data":  duplicates,
		"error": "",
	})
}

// getLargeFiles 获取大文件
func (a *API) getLargeFiles(c fiber.Ctx) error {
	log.Debug().Msg("Finding large files")

	largeFiles, err := a.cleaner.FindLargeFiles()
	if err != nil {
		log.Error().Err(err).Msg("Error finding large files")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"data":  []interface{}{},
			"error": err.Error(),
		})
	}

	log.Info().Int("count", len(largeFiles)).Msg("Found large files")

	if len(largeFiles) == 0 {
		return c.JSON(fiber.Map{
			"data":  []interface{}{},
			"error": "",
		})
	}

	return c.JSON(fiber.Map{
		"data":  largeFiles,
		"error": "",
	})
}

// getSimilarImages 获取相似图片
func (a *API) getSimilarImages(c fiber.Ctx) error {
	log.Debug().Msg("Finding similar images")

	similarImages, err := a.cleaner.FindSimilarImages()
	if err != nil {
		log.Error().Err(err).Msg("Error finding similar images")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"data":  []interface{}{},
			"error": err.Error(),
		})
	}

	log.Info().Int("count", len(similarImages)).Msg("Found similar images")

	if len(similarImages) == 0 {
		return c.JSON(fiber.Map{
			"data":  []interface{}{},
			"error": "",
		})
	}

	return c.JSON(fiber.Map{
		"data":  similarImages,
		"error": "",
	})
}

// getDeletedFiles 获取已标记为删除的图片
func (a *API) getDeletedFiles(c fiber.Ctx) error {
	log.Debug().Msg("Finding deleted files")

	deletedFiles, err := a.cleaner.FindDeletedFiles()
	if err != nil {
		log.Error().Err(err).Msg("Error finding deleted files")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"data":  []interface{}{},
			"error": err.Error(),
		})
	}

	log.Info().Int("count", len(deletedFiles)).Msg("Found deleted files")

	if len(deletedFiles) == 0 {
		return c.JSON(fiber.Map{
			"data":  []interface{}{},
			"error": "",
		})
	}

	return c.JSON(fiber.Map{
		"data":  deletedFiles,
		"error": "",
	})
}

// markForDeletion 标记文件为待删除
func (a *API) markForDeletion(c fiber.Ctx) error {
	log.Debug().Msg("Processing mark for deletion request")

	var req struct {
		FileIDs []uint32 `json:"fileIds"`
	}

	if err := c.Bind().Body(&req); err != nil {
		log.Error().Err(err).Msg("Invalid request format for marking files")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request format",
		})
	}

	log.Debug().Interface("fileIds", req.FileIDs).Msg("Marking files for deletion")

	if err := a.cleaner.MarkFilesForDeletion(req.FileIDs); err != nil {
		log.Error().Err(err).Interface("fileIds", req.FileIDs).Msg("Failed to mark files for deletion")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	log.Info().Int("count", len(req.FileIDs)).Msg("Files marked for deletion")
	return c.JSON(fiber.Map{
		"success": true,
		"message": "Files marked for deletion",
	})
}

// deleteFiles 永久删除文件
func (a *API) deleteFiles(c fiber.Ctx) error {
	log.Debug().Msg("Processing delete files request")

	var req struct {
		FileIDs []uint32 `json:"fileIds"`
	}

	if err := c.Bind().Body(&req); err != nil {
		log.Error().Err(err).Msg("Invalid request format for deleting files")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request format",
		})
	}

	log.Debug().Interface("fileIds", req.FileIDs).Msg("Deleting files from system")

	if err := a.cleaner.DeleteFilesFromSystem(req.FileIDs); err != nil {
		log.Error().Err(err).Interface("fileIds", req.FileIDs).Msg("Failed to delete files from system")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	log.Info().Int("count", len(req.FileIDs)).Msg("Files deleted successfully")
	return c.JSON(fiber.Map{
		"success": true,
		"message": "Files deleted successfully",
	})
}

// startScan 开始文件扫描
func (a *API) startScan(c fiber.Ctx) error {
	log.Debug().Msg("Processing start scan request")

	// 如果已经在扫描中，返回错误
	if a.scanner.IsScanning() {
		log.Warn().Msg("Attempted to start scan while one is already in progress")
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error": "Scan already in progress",
		})
	}

	// 异步执行扫描操作
	go func() {
		log.Info().Msg("Starting asynchronous file scan")
		err := a.scanner.Scan()
		if err != nil {
			log.Error().Err(err).Msg("Scan operation failed")
			return
		}
		log.Info().Msg("File scan completed successfully")
	}()

	log.Info().Msg("Scan request accepted")
	return c.JSON(fiber.Map{
		"success": true,
		"message": "Scan started",
	})
}
