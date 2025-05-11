package utils

import (
	"bytes"

	"github.com/corona10/goimagehash"
	"goclean/config"
	"image"
	"image/jpeg"
	"os"

	"github.com/disintegration/imaging"
	"github.com/pkg/errors"
)

// GetImageHash calculates the perceptual hash of an image with optimized performance
func GetImageHash(path string) (hash uint64, err error) {
	// Open image file
	file, err := os.Open(path)
	if err != nil {
		return 0, errors.Wrap(err, "failed to open image file")
	}
	defer file.Close()

	// Decode image with scaling based on format
	var img image.Image
	img, err = imaging.Decode(file)
	if err != nil {
		return 0, errors.Wrap(err, "failed to decode image")
	}

	// Resize to 8x8 for Average Hash
	resized := imaging.Resize(img, 128, 128, imaging.NearestNeighbor)
	img = nil // Release original image memory early

	// Calculate Average Hash
	imgHash, _ := goimagehash.PerceptionHash(resized)

	return imgHash.GetHash(), nil
}

// isJPEG checks if the file is a JPEG by reading the first two bytes
func isJPEG(file *os.File) bool {
	buf := make([]byte, 2)
	if _, err := file.ReadAt(buf, 0); err != nil {
		return false
	}
	return buf[0] == 0xFF && buf[1] == 0xD8
}

// decodeJPEGWithScale decodes a JPEG image and scales it to 1/8 of its original size
func decodeJPEGWithScale(file *os.File) (image.Image, error) {
	// Reset file pointer
	if _, err := file.Seek(0, 0); err != nil {
		return nil, errors.Wrap(err, "failed to reset file pointer")
	}

	// Decode the full JPEG image
	img, err := jpeg.Decode(file)
	if err != nil {
		return nil, errors.Wrap(err, "failed to decode JPEG")
	}

	// Get original dimensions
	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	// Calculate target dimensions (1/8 of original size)
	targetWidth := width / 8
	targetHeight := height / 8

	// Ensure dimensions are at least 1 pixel
	if targetWidth < 1 {
		targetWidth = 1
	}
	if targetHeight < 1 {
		targetHeight = 1
	}

	// Scale the image using the imaging library
	scaledImg := imaging.Resize(img, targetWidth, targetHeight, imaging.NearestNeighbor)

	return scaledImg, nil
}

func averageHash(img image.Image) uint64 {
	// 确保图像是8x8
	bounds := img.Bounds()
	if bounds.Dx() != 8 || bounds.Dy() != 8 {
		panic("image must be 8x8")
	}

	// 单次遍历计算灰度总和
	var sum uint64
	pixels := make([]uint32, 64) // 存储每个像素的灰度值
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			gray := (19595*r + 38470*g + 7471*b) >> 16 // 快速灰度转换
			sum += uint64(gray)
			pixels[y*8+x] = uint32(gray)
		}
	}
	avg := sum / 64

	// 生成哈希
	var hash uint64
	for i, gray := range pixels {
		if uint64(gray) > avg {
			hash |= 1 << uint(i)
		}
	}
	return hash
}

func GetImagePreview(path string) (hash uint64, preview []byte, err error) {
	// Open image file
	file, err := os.Open(path)
	if err != nil {
		return 0, nil, errors.Wrap(err, "failed to open image file")
	}
	defer file.Close()

	// Decode image
	img, err := imaging.Decode(file, imaging.AutoOrientation(true))
	if err != nil {
		return 0, nil, errors.Wrap(err, "failed to decode image")
	}

	// Calculate aspect ratio
	bounds := img.Bounds()
	aspectRatio := float64(bounds.Dx()) / float64(bounds.Dy())
	var newWidth, newHeight int
	if aspectRatio > 1 {
		newWidth = config.PreviewSize
		newHeight = int(float64(config.PreviewSize) / aspectRatio)
	} else {
		newHeight = config.PreviewSize
		newWidth = int(float64(config.PreviewSize) * aspectRatio)
	}

	// Resize image using a faster algorithm
	resized := imaging.Resize(img, newWidth, newHeight, imaging.NearestNeighbor)
	img = nil // Release original image memory early

	// Generate perceptual hash directly from resized image
	hashObj, err := goimagehash.PerceptionHash(resized)
	if err != nil {
		return 0, nil, errors.Wrap(err, "failed to generate perceptual hash")
	}
	phash := hashObj.GetHash()

	// Encode resized image to JPEG for preview
	var buf bytes.Buffer
	if err := imaging.Encode(&buf, resized, imaging.JPEG); err != nil {
		return 0, nil, errors.Wrap(err, "failed to encode resized image")
	}
	preview = buf.Bytes()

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
