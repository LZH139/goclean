package utils

import (
	"bytes"
	"github.com/corona10/goimagehash"
	"github.com/disintegration/imaging"
	"github.com/pkg/errors"
	"goclean/config"
	"image"
	"os"
)

func GetImageHash(path string) (hash uint64, err error) {
	// Open image file
	file, err := os.Open(path)
	if err != nil {
		return 0, errors.Wrap(err, "failed to open image file")
	}
	defer file.Close()

	// Decode image
	img, err := imaging.Decode(file)
	if err != nil {
		return 0, errors.Wrap(err, "failed to decode image")
	}

	// Generate perceptual hash
	hashObj, err := goimagehash.PerceptionHash(img)
	if err != nil {
		return 0, errors.Wrap(err, "failed to generate perceptual hash")
	}

	return hashObj.GetHash(), nil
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
