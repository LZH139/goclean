package api

import (
	"embed"
	"encoding/base64"
	"fmt"
	"github.com/gofiber/fiber/v3"
	"goclean/cleaner"
	"goclean/logger"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// API 封装了与清理器交互的HTTP API
type API struct {
	app     *fiber.App
	cleaner *cleaner.Cleaner
	assets  embed.FS // 嵌入资源字段
}

// NewAPI 创建一个新的API实例
func NewAPI(rootDir string, assets embed.FS) *API {
	logger.Info().Str("rootDir", rootDir).Msg("Creating new API instance")
	app := fiber.New()
	cleanerInstance := cleaner.NewCleaner(rootDir, "./preview")
	api := &API{
		app:     app,
		cleaner: cleanerInstance,
		assets:  assets,
	}

	// 设置API路由
	api.setupRoutes()

	// 设置前端文件服务
	api.setupStaticFiles()

	logger.Debug().Msg("API routes configured")
	return api
}

// setupStaticFiles 设置前端静态文件服务
func (a *API) setupStaticFiles() {
	logger.Debug().Msg("Setting up static file serving")

	// 从embed.FS创建子文件系统，指向build目录
	buildFS, err := fs.Sub(a.assets, "web/dist")
	if err != nil {
		logger.Error().Err(err).Msg("Failed to create sub filesystem for frontend files")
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

	logger.Debug().Msg("Static file serving setup completed")
}

// serveFileContent 从嵌入的文件系统提供单个文件内容
func serveFileContent(c fiber.Ctx, buildFS fs.FS, fsPath string) error {
	file, err := buildFS.Open(fsPath)
	if err != nil {
		logger.Error().Err(err).Str("path", fsPath).Msg("Failed to open file")
		return c.Status(fiber.StatusNotFound).SendString("File not found")
	}
	defer file.Close()

	content, err := fs.ReadFile(buildFS, fsPath)
	if err != nil {
		logger.Error().Err(err).Str("path", fsPath).Msg("Failed to read file")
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
	logger.Debug().Msg("Setting up API routes")

	// 状态端点
	a.app.Get("/api/status", a.getScanStatus)
	a.app.Get("/api/stats", a.getStats)

	// 文件操作端点
	a.app.Get("/api/same-files", a.getSameFiles)
	a.app.Get("/api/large-files", a.getLargeFiles)
	a.app.Get("/api/similar-images", a.getSimilarImages)
	a.app.Get("/api/deleted-files", a.getDeletedFiles)
	a.app.Get("/api/preview/:filename", a.getFilePreview)
	a.app.Post("/api/files-by-type", a.getFilesByType)

	// 删除操作端点
	a.app.Post("/api/mark-for-deletion", a.markForDeletion)
	a.app.Post("/api/delete-files", a.deleteFiles)

	// 扫描操作
	a.app.Post("/api/scan", a.startScan)

	logger.Debug().Msg("API routes setup completed")
}

// Start 启动API服务器
func (a *API) Start(port string) error {
	logger.Info().Str("port", port).Msg("Starting API server")

	// 确保端口格式为 ":port"
	addr := ":" + port
	if err := a.app.Listen(addr); err != nil {
		return fmt.Errorf("failed to listen: %w", err)
	}
	return nil
}

// getFilePreview 获取预览文件夹中的文件内容（图片或文本）
func (a *API) getFilePreview(c fiber.Ctx) error {
	logger.Debug().Msg("Processing file preview request")

	filename := c.Params("filename")
	if filename == "" {
		logger.Error().Msg("No filename provided for preview")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Filename is required",
		})
	}

	// 构建预览文件夹路径
	previewPath := filepath.Join(a.cleaner.PreviewFolder, filename)
	logger.Debug().Str("path", previewPath).Msg("Attempting to read preview file")

	// 读取文件内容
	content, err := os.ReadFile(previewPath)
	if err != nil {
		logger.Error().Err(err).Str("filename", filename).Msg("Failed to read preview file")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to read file",
		})
	}

	// 判断文件类型
	ext := strings.ToLower(filepath.Ext(filename))
	logger.Debug().Str("extension", ext).Msg("Determining file type")

	switch ext {
	case ".jpg":
		// 对于图片，返回base64编码
		contentType := "image/" + strings.TrimPrefix(ext, ".")
		if ext == ".jpg" {
			contentType = "image/jpeg"
		}
		base64Content := base64.StdEncoding.EncodeToString(content)

		logger.Info().Str("filename", filename).Msg("Returning image preview")
		return c.JSON(fiber.Map{
			"type":        "image",
			"contentType": contentType,
			"content":     base64Content,
		})

	case ".txt":
		// 对于文本文件，直接返回内容
		logger.Info().Str("filename", filename).Msg("Returning text preview")
		return c.JSON(fiber.Map{
			"type":        "text",
			"contentType": "text/plain",
			"content":     string(content),
		})

	default:
		logger.Error().Str("filename", filename).Str("extension", ext).Msg("Unsupported file type for preview")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Unsupported file type",
		})
	}
}

// getScanStatus 获取当前扫描进度
func (a *API) getScanStatus(c fiber.Ctx) error {
	logger.Debug().Msg("Getting scan status")

	progress := a.cleaner.GetScanProgress()

	logger.Debug().
		Int("totalFiles", progress.TotalFiles).
		Int("processed", progress.Processed).
		Str("currentFile", progress.CurrentFile).
		Bool("isScanning", a.cleaner.IsScanning()).
		Msg("Retrieved scan status")

	return c.JSON(fiber.Map{
		"scanning":      a.cleaner.IsScanning(),
		"totalFiles":    progress.TotalFiles,
		"processed":     progress.Processed,
		"currentFile":   progress.CurrentFile,
		"startTime":     progress.StartTime,
		"estimatedTime": progress.EstimatedTime.Seconds(),
	})
}

// getStats 获取文件统计信息
func (a *API) getStats(c fiber.Ctx) error {
	logger.Debug().Msg("Getting file statistics")

	stats, err := a.cleaner.Stat()
	if err != nil {
		logger.Error().Err(err).Msg("Failed to get file statistics")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	logger.Debug().
		Int("totalFiles", stats.Files).
		Int64("totalSize", stats.SizeInBytes).
		Msg("Retrieved file statistics")

	return c.JSON(stats)
}

// getFilesByType 获取指定类型的文件
func (a *API) getFilesByType(c fiber.Ctx) error {
	logger.Debug().Msg("Finding files by type")

	var req struct {
		FileType string `json:"fileType"`
	}

	if err := c.Bind().Body(&req); err != nil {
		logger.Error().Err(err).Msg("Invalid request format for getting files by type")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"data":  []interface{}{},
			"error": "Invalid request format",
		})
	}

	logger.Debug().Str("fileType", req.FileType).Msg("Searching for files with type")

	files, err := a.cleaner.FindFilesByType(req.FileType)
	if err != nil {
		logger.Error().Err(err).Str("fileType", req.FileType).Msg("Error finding files by type")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"data":  []interface{}{},
			"error": err.Error(),
		})
	}

	logger.Info().Int("count", len(files)).Str("fileType", req.FileType).Msg("Found files by type")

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
	logger.Debug().Msg("Finding duplicate files")

	duplicates, err := a.cleaner.FindSameFiles()
	if err != nil {
		logger.Error().Err(err).Msg("Error finding duplicate files")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"data":  []interface{}{},
			"error": err.Error(),
		})
	}

	logger.Info().Int("count", len(duplicates)).Msg("Found duplicate files")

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
	logger.Debug().Msg("Finding large files")

	largeFiles, err := a.cleaner.FindLargeFiles()
	if err != nil {
		logger.Error().Err(err).Msg("Error finding large files")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"data":  []interface{}{},
			"error": err.Error(),
		})
	}

	logger.Info().Int("count", len(largeFiles)).Msg("Found large files")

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
	logger.Debug().Msg("Finding similar images")

	similarImages, err := a.cleaner.FindSimilarImages()
	if err != nil {
		logger.Error().Err(err).Msg("Error finding similar images")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"data":  []interface{}{},
			"error": err.Error(),
		})
	}

	logger.Info().Int("count", len(similarImages)).Msg("Found similar images")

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
	logger.Debug().Msg("Finding deleted files")

	deletedFiles, err := a.cleaner.FindDeletedFiles()
	if err != nil {
		logger.Error().Err(err).Msg("Error finding deleted files")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"data":  []interface{}{},
			"error": err.Error(),
		})
	}

	logger.Info().Int("count", len(deletedFiles)).Msg("Found deleted files")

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
	logger.Debug().Msg("Processing mark for deletion request")

	var req struct {
		FileIDs []int `json:"fileIds"`
	}

	if err := c.Bind().Body(&req); err != nil {
		logger.Error().Err(err).Msg("Invalid request format for marking files")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request format",
		})
	}

	logger.Debug().Interface("fileIds", req.FileIDs).Msg("Marking files for deletion")

	if err := a.cleaner.MarkFilesForDeletion(req.FileIDs); err != nil {
		logger.Error().Err(err).Interface("fileIds", req.FileIDs).Msg("Failed to mark files for deletion")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	logger.Info().Int("count", len(req.FileIDs)).Msg("Files marked for deletion")
	return c.JSON(fiber.Map{
		"success": true,
		"message": "Files marked for deletion",
	})
}

// deleteFiles 永久删除文件
func (a *API) deleteFiles(c fiber.Ctx) error {
	logger.Debug().Msg("Processing delete files request")

	var req struct {
		FileIDs []int `json:"fileIds"`
	}

	if err := c.Bind().Body(&req); err != nil {
		logger.Error().Err(err).Msg("Invalid request format for deleting files")
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request format",
		})
	}

	logger.Debug().Interface("fileIds", req.FileIDs).Msg("Deleting files from system")

	if err := a.cleaner.DeleteFilesFromSystem(req.FileIDs); err != nil {
		logger.Error().Err(err).Interface("fileIds", req.FileIDs).Msg("Failed to delete files from system")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	logger.Info().Int("count", len(req.FileIDs)).Msg("Files deleted successfully")
	return c.JSON(fiber.Map{
		"success": true,
		"message": "Files deleted successfully",
	})
}

// startScan 开始文件扫描
func (a *API) startScan(c fiber.Ctx) error {
	logger.Debug().Msg("Processing start scan request")

	// 如果已经在扫描中，返回错误
	if a.cleaner.IsScanning() {
		logger.Warn().Msg("Attempted to start scan while one is already in progress")
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error": "Scan already in progress",
		})
	}

	// 异步执行扫描操作
	go func() {
		logger.Info().Msg("Starting asynchronous file scan")
		err := a.cleaner.Scan()
		if err != nil {
			logger.Error().Err(err).Msg("Scan operation failed")
			return
		}
		logger.Info().Msg("File scan completed successfully")
	}()

	logger.Info().Msg("Scan request accepted")
	return c.JSON(fiber.Map{
		"success": true,
		"message": "Scan started",
	})
}
