package previewer

import (
	"bytes"
	"fmt"
	"github.com/disintegration/imaging"
	"github.com/gabriel-vasile/mimetype"
	"goclean/config"
	"goclean/models"
	"goclean/utils"
	"image"
	"image/jpeg"
	"os"
	"strings"
)

type TreeNode struct {
	Name     string
	Children map[string]*TreeNode
	IsDir    bool
}

// FilePreviewer 文件预览生成器
type FilePreviewer struct {
	PreviewPath string
}

// NewFilePreviewer 创建新的预览生成器
func NewFilePreviewer(previewPath string) *FilePreviewer {
	if err := os.MkdirAll(previewPath, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create preview directory: %v\n", err)
	}
	return &FilePreviewer{
		PreviewPath: previewPath,
	}
}

// GeneratePreview 生成预览并返回唯一文件名
func (fp *FilePreviewer) GeneratePreview(filePath string) (models.Preview, error) {
	mtype, err := mimetype.DetectFile(filePath)
	if err != nil {
		return models.Preview{}, fmt.Errorf("detect MIME type failed: %v", err)
	}

	switch {
	case mtype.Is("image/jpeg"),
		mtype.Is("image/png"),
		mtype.Is("image/gif"),
		mtype.Is("image/bmp"):
		return models.Preview{}, nil

	case mtype.Is("video/mp4") && !mtype.Is("audio/mp4"): // 明确排除音频
		img, err := readVideo(filePath)
		if err != nil {
			return models.Preview{}, err
		}
		return fp.generatePreview(img)

	case mtype.Is("video/x-msvideo"),
		mtype.Is("video/x-matroska"),
		mtype.Is("video/quicktime"):
		img, err := readVideo(filePath)
		if err != nil {
			return models.Preview{}, err
		}
		return fp.generatePreview(img)

	case mtype.Is("application/pdf"):
		img, err := readPdf(filePath)
		if err != nil {
			return models.Preview{}, err
		}
		return fp.generatePreview(img)

	case mtype.Is("application/epub+zip"):
		str, err := readPlainText(filePath)
		if err != nil {
			return models.Preview{}, err
		}
		return models.Preview{
			Type: "text",
			Data: []byte(str),
		}, nil

	case mtype.Is("application/vnd.openxmlformats-officedocument.wordprocessingml.document"):
		str, err := readOfficeFiles(filePath, "docx")
		if err != nil {
			return models.Preview{}, err
		}
		return models.Preview{
			Type: "text",
			Data: []byte(str),
		}, nil

	case mtype.Is("application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"):
		str, err := readOfficeFiles(filePath, "xlsx")
		if err != nil {
			return models.Preview{}, err
		}
		return models.Preview{
			Type: "text",
			Data: []byte(str),
		}, nil

	case mtype.Is("application/vnd.openxmlformats-officedocument.presentationml.presentation"):
		str, err := readOfficeFiles(filePath, "pptx")
		if err != nil {
			return models.Preview{}, err
		}
		return models.Preview{
			Type: "text",
			Data: []byte(str),
		}, nil

	case strings.HasPrefix(mtype.String(), "text/"):
		str, err := readPlainText(filePath)
		if err != nil {
			return models.Preview{}, err
		}
		return models.Preview{
			Type: "text",
			Data: []byte(str),
		}, nil
	case mtype.Is("application/zip"):
		str, err := readCompressedDir(filePath, "zip")
		if err != nil {
			return models.Preview{}, err
		}
		return models.Preview{
			Type: "text",
			Data: []byte(str),
		}, nil

	case mtype.Is("application/x-rar-compressed"):
		str, err := readCompressedDir(filePath, "rar")
		if err != nil {
			return models.Preview{}, err
		}
		return models.Preview{
			Type: "text",
			Data: []byte(str),
		}, nil

	case mtype.Is("application/x-7z-compressed"):
		str, err := readCompressedDir(filePath, "7z")
		if err != nil {
			return models.Preview{}, err
		}
		return models.Preview{
			Type: "text",
			Data: []byte(str),
		}, nil

	case mtype.Is("application/gzip"):
		if strings.HasSuffix(strings.ToLower(filePath), ".tar.gz") ||
			strings.HasSuffix(strings.ToLower(filePath), ".tgz") {
			str, err := readCompressedDir(filePath, "gz")
			if err != nil {
				return models.Preview{}, err
			}
			return models.Preview{
				Type: "text",
				Data: []byte(str),
			}, nil
		}
		return models.Preview{}, nil

	default:
		return models.Preview{}, nil
	}
}

func (fp *FilePreviewer) GenerateClearPreview(filePath string) ([]byte, error) {
	// Detect MIME type of the file
	mtype, err := mimetype.DetectFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("detect MIME type failed: %v", err)
	}

	switch {
	case mtype.Is("image/jpeg"), mtype.Is("image/png"), mtype.Is("image/gif"), mtype.Is("image/bmp"):
		pic, err := readImage(filePath)
		if err != nil {
			return nil, err
		}
		return fp.compressImage(pic)
	case mtype.Is("video/mp4") && !mtype.Is("audio/mp4"): // 明确排除音频
		pic, err := readVideo(filePath)
		if err != nil {
			return nil, err
		}
		return fp.compressImage(pic)

	case mtype.Is("video/x-msvideo"),
		mtype.Is("video/x-matroska"),
		mtype.Is("video/quicktime"):
		pic, err := readVideo(filePath)
		if err != nil {
			return nil, err
		}
		return fp.compressImage(pic)
	case mtype.Is("application/pdf"):
		pic, err := readPdf(filePath)
		if err != nil {
			return nil, err
		}
		return fp.compressImage(pic)
	default:
		return nil, fmt.Errorf("unsupported file type: %s", mtype.String())
	}
}

// compressImage resizes and compresses the image to fit within size constraints.
func (fp *FilePreviewer) compressImage(img image.Image) ([]byte, error) {
	// Calculate resized dimensions while maintaining aspect ratio
	bounds := img.Bounds()
	aspectRatio := float64(bounds.Dx()) / float64(bounds.Dy())
	var newWidth, newHeight int

	if aspectRatio > 1 {
		newWidth = config.ClearPreviewSize
		newHeight = int(float64(config.ClearPreviewSize) / aspectRatio)
	} else {
		newHeight = config.ClearPreviewSize
		newWidth = int(float64(config.ClearPreviewSize) * aspectRatio)
	}

	// Resize image
	compressedImg := imaging.Resize(img, newWidth, newHeight, imaging.Lanczos)

	// Encode the resized image to JPEG (you can change to PNG if needed)
	var buf bytes.Buffer
	err := jpeg.Encode(&buf, compressedImg, &jpeg.Options{Quality: 80})
	if err != nil {
		return nil, fmt.Errorf("failed to encode image: %v", err)
	}

	// Compress the encoded image data
	compressedData, err := utils.Compress(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("failed to compress image: %v", err)
	}

	return compressedData, nil
}

func (fp *FilePreviewer) generatePreview(img image.Image) (models.Preview, error) {

	// 计算缩放后的尺寸，保持原图像长宽比
	bounds := img.Bounds()
	aspectRatio := float64(bounds.Dx()) / float64(bounds.Dy())
	var newWidth, newHeight int

	if aspectRatio > 1 {
		// 宽图：宽度设为 PreviewSize，高度按比例计算
		newWidth = config.PreviewSize
		newHeight = int(float64(config.PreviewSize) / aspectRatio)
	} else {
		// 高图或正方形：高度设为 PreviewSize，宽度按比例计算
		newHeight = config.PreviewSize
		newWidth = int(float64(config.PreviewSize) * aspectRatio)
	}

	// 缩放图像，保持长宽比，使用 Lanczos 滤波器
	compressedImg := imaging.Resize(img, newWidth, newHeight, imaging.Lanczos)

	var buf bytes.Buffer
	// 将图像编码为 JPEG 格式
	err := jpeg.Encode(&buf, compressedImg, &jpeg.Options{Quality: config.JPEGQuality})
	if err != nil {
		return models.Preview{}, err
	}

	return models.Preview{
		Type: "image",
		Data: buf.Bytes(),
	}, nil
}
