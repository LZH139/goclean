package config

// Cleaner Settings
const (
	PreviewFolderName = "preview"
	GocleanPath       = "./goc"
)

// Scanner Settings
const (
	// 单线程处理像素数
	LargePixelCount = 4000 * 3000
	// 最大可处理像素
	MaxPixelCount = 6000 * 8000

	// 单线程处理文件限度
	LargePicThreshold = 10 * 1024 * 1024
	// 最大可处理文件
	MaxPicThreshold = 20 * 1024 * 1024
)

// Test
const (
	// EnableTimeTracking 控制是否启用时间记录功能
	EnableTimeTracking = true
)

// Logger Settings
const (
	LoggerFileName = "log.log"
)

// DB Settings
const (
	DefaultDBFile = "db"
	SystemInfoId  = "system_info"
)

// Clear Preview Settings
const (
	InitJPEGQuality  = 85
	ClearPreviewSize = 1080
	MaxFileSize      = 15 * 1024 * 1024 // 100KB
)

// Previewer
const (
	PreviewSize  = 128 // 预览图片尺寸
	JPEGQuality  = 80  // JPEG压缩质量
	MaxTextLines = 100 // 最大读取行数
)
