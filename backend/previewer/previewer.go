package previewer

// TODO(zhiHang Liu, 2025,05,11): add full test of each methods and improve compatibility

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"strings"

	"github.com/disintegration/imaging"
	"github.com/gabriel-vasile/mimetype"
	"goclean/config"
	"goclean/utils"
)

type PreviewType string

const (
	Image PreviewType = "image"
	Text  PreviewType = "text"
)

// GenerateMiniPreview 生成迷你预览
func GenerateMiniPreview(filePath string) (PreviewType, []byte, error) {
	mtype, err := mimetype.DetectFile(filePath)
	if err != nil {
		return "", nil, fmt.Errorf("detect MIME type failed: %v", err)
	}

	switch mtype.String() {
	case "image/jpeg", "image/png", "image/gif", "image/bmp":
		return generateImagePreview(filePath, config.PreviewSize)
	case "video/mp4":
		if mtype.Is("audio/mp4") {
			return "", nil, nil
		}
		return generateVideoPreview(filePath, config.PreviewSize)
	case "video/x-msvideo", "video/x-matroska", "video/quicktime":
		return generateVideoPreview(filePath, config.PreviewSize)
	case "application/pdf":
		return generatePDFPreview(filePath, config.PreviewSize)
	case "application/epub+zip":
		return generateTextPreview(filePath, readPlainText)
	case "application/vnd.openxmlformats-officedocument.wordprocessingml.document":
		return generateTextPreview(filePath, func(path string) (string, error) { return readOfficeFiles(path, "docx") })
	case "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":
		return generateTextPreview(filePath, func(path string) (string, error) { return readOfficeFiles(path, "xlsx") })
	case "application/vnd.openxmlformats-officedocument.presentationml.presentation":
		return generateTextPreview(filePath, func(path string) (string, error) { return readOfficeFiles(path, "pptx") })
	case "application/zip":
		return generateTextPreview(filePath, func(path string) (string, error) { return readCompressedDir(path, "zip") })
	case "application/x-rar-compressed":
		return generateTextPreview(filePath, func(path string) (string, error) { return readCompressedDir(path, "rar") })
	case "application/x-7z-compressed":
		return generateTextPreview(filePath, func(path string) (string, error) { return readCompressedDir(path, "7z") })
	case "application/gzip":
		if strings.HasSuffix(strings.ToLower(filePath), ".tar.gz") || strings.HasSuffix(strings.ToLower(filePath), ".tgz") {
			return generateTextPreview(filePath, func(path string) (string, error) { return readCompressedDir(path, "gz") })
		}
		return "", nil, nil
	default:
		if strings.HasPrefix(mtype.String(), "text/") {
			return generateTextPreview(filePath, readPlainText)
		}
		return "", nil, nil
	}
}

// GenerateFullPreview 生成完整预览
func GenerateFullPreview(filePath string) (PreviewType, []byte, error) {
	mtype, err := mimetype.DetectFile(filePath)
	if err != nil {
		return "", nil, fmt.Errorf("detect MIME type failed: %v", err)
	}

	switch mtype.String() {
	case "image/jpeg", "image/png", "image/gif", "image/bmp":
		return generateImagePreview(filePath, config.ClearPreviewSize)
	case "video/mp4":
		if mtype.Is("audio/mp4") {
			return "", nil, fmt.Errorf("unsupported file type: %s", mtype.String())
		}
		return generateVideoPreview(filePath, config.ClearPreviewSize)
	case "video/x-msvideo", "video/x-matroska", "video/quicktime":
		return generateVideoPreview(filePath, config.ClearPreviewSize)
	case "application/pdf":
		return generatePDFPreview(filePath, config.ClearPreviewSize)
	default:
		return "", nil, fmt.Errorf("unsupported file type: %s", mtype.String())
	}
}

// generateImagePreview 生成图像预览
func generateImagePreview(filePath string, size int) (PreviewType, []byte, error) {
	img, err := readImage(filePath)
	if err != nil {
		return "", nil, err
	}
	data, err := compressImage(img, size)
	return Image, data, err
}

// generateVideoPreview 生成视频预览
func generateVideoPreview(filePath string, size int) (PreviewType, []byte, error) {
	img, err := readVideo(filePath)
	if err != nil {
		return "", nil, err
	}
	data, err := compressImage(img, size)
	return Image, data, err
}

// generatePDFPreview 生成PDF预览
func generatePDFPreview(filePath string, size int) (PreviewType, []byte, error) {
	img, err := readPdf(filePath)
	if err != nil {
		return "", nil, err
	}
	data, err := compressImage(img, size)
	return Image, data, err
}

// generateTextPreview 生成文本预览
func generateTextPreview(filePath string, reader func(string) (string, error)) (PreviewType, []byte, error) {
	text, err := reader(filePath)
	if err != nil {
		return "", nil, err
	}

	// 添加压缩步骤，与图像处理保持一致
	compressedData, err := utils.Compress([]byte(text))
	if err != nil {
		return "", nil, fmt.Errorf("failed to compress text: %v", err)
	}

	return Text, compressedData, nil
}

// compressImage 压缩并调整图像大小
func compressImage(img image.Image, size int) ([]byte, error) {
	bounds := img.Bounds()
	aspectRatio := float64(bounds.Dx()) / float64(bounds.Dy())
	width, height := calculateDimensions(size, aspectRatio)

	resizedImg := imaging.Resize(img, width, height, imaging.Lanczos)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, resizedImg, &jpeg.Options{Quality: config.JPEGQuality}); err != nil {
		return nil, fmt.Errorf("failed to encode image: %v", err)
	}

	compressedData, err := utils.Compress(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("failed to compress image: %v", err)
	}

	return compressedData, nil
}

// calculateDimensions 计算调整后的图像尺寸
func calculateDimensions(size int, aspectRatio float64) (width, height int) {
	if aspectRatio > 1 {
		return size, int(float64(size) / aspectRatio)
	}
	return int(float64(size) * aspectRatio), size
}
