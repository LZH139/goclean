package imageReader

import (
	"fmt"
	"github.com/chai2010/webp"
	"goclean/utils"
	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
)

// Supported image extensions
var imageExtensions = map[string]bool{
	"jpg":  true,
	"jpeg": true,
	"png":  true,
	"gif":  true,
	"bmp":  true,
	"webp": true,
	"tiff": true,
	".tif": true,
}

// OpenImage opens an image file and returns it as image.Image
func OpenImage(filePath string) (image.Image, error) {

	fileType := utils.GetFileType(filePath)
	if !imageExtensions[fileType] {

		return nil, fmt.Errorf("unsupported image format: %s", fileType)
	}

	// Open the file
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open image: %w", err)
	}
	defer file.Close()

	// Decode based on file extension
	switch fileType {
	case "jpg", "jpeg":
		img, err := jpeg.Decode(file)
		if err != nil {
			return nil, fmt.Errorf("failed to decode JPEG: %w", err)
		}
		return img, nil

	case "png":
		img, err := png.Decode(file)
		if err != nil {
			return nil, fmt.Errorf("failed to decode PNG: %w", err)
		}
		return img, nil

	case "gif":
		img, err := gif.Decode(file)
		if err != nil {
			return nil, fmt.Errorf("failed to decode GIF: %w", err)
		}
		return img, nil

	case "bmp":
		img, err := bmp.Decode(file)
		if err != nil {
			return nil, fmt.Errorf("failed to decode BMP: %w", err)
		}
		return img, nil

	case "webp":
		img, err := webp.Decode(file)
		if err != nil {
			return nil, fmt.Errorf("failed to decode WebP: %w", err)
		}
		return img, nil

	case "tiff", "tif":
		// Fallback to standard TIFF decoder
		img, err := tiff.Decode(file)
		if err != nil {
			return nil, fmt.Errorf("failed to decode TIFF: %w", err)
		}
		return img, nil

	default:
		return nil, fmt.Errorf("unsupported image format: %s", fileType)
	}
}
