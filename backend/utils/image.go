package utils

import (
	"bytes"
	"github.com/corona10/goimagehash"
	"github.com/disintegration/imaging"
	"github.com/pkg/errors"
	"goclean/config"
	"image"
	"image/jpeg"
	"os"
	"runtime"
)

// GetImageHash generates a perceptual hash and returns a 256x256 preview image for an image file.
// Supports JPEG, PNG, GIF, BMP, TIFF, and WebP formats.
func GetImageHash(path string) (hash uint64, preview []byte, err error) {
	// Open image file
	file, err := os.Open(path)
	if err != nil {
		return 0, nil, errors.Wrap(err, "failed to open image file")
	}
	defer file.Close()

	// Decode and resize image in memory (supports WebP, JPEG, PNG, GIF, BMP, TIFF)
	img, err := imaging.Decode(file, imaging.AutoOrientation(true))
	if err != nil {
		return 0, nil, errors.Wrap(err, "failed to decode image")
	}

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

	// Resize to 256x256
	resized := imaging.Resize(img, newWidth, newHeight, imaging.Lanczos)
	img = nil // Release original image memory early

	// Encode resized image to JPEG in memory
	var buf bytes.Buffer
	if err := imaging.Encode(&buf, resized, imaging.JPEG); err != nil {
		resized = nil
		return 0, nil, errors.Wrap(err, "failed to encode resized image")
	}

	// Store preview as JPEG bytes
	preview = buf.Bytes()

	// Decode JPEG buffer back to image.Image for hashing
	decodedImg, err := jpeg.Decode(&buf)
	if err != nil {
		resized = nil
		return 0, nil, errors.Wrap(err, "failed to decode JPEG buffer")
	}
	resized = nil // Release resized image memory early

	// Generate perceptual hash
	hashObj, err := goimagehash.PerceptionHash(decodedImg)
	if err != nil {
		return 0, nil, errors.Wrap(err, "failed to generate perceptual hash")
	}

	phash := hashObj.GetHash()
	runtime.GC() // Suggest garbage collection

	return phash, preview, nil
}

func GetImagePixel(path string) (int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	cfg, _, err := image.DecodeConfig(file)
	return int64(cfg.Width * cfg.Height), err
}
