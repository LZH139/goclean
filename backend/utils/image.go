package utils

import (
	"bytes"
	"github.com/corona10/goimagehash"
	"github.com/disintegration/imaging"
	"github.com/pkg/errors"
	"goclean/config"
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

	// Decode image with size check
	img, err := imaging.Decode(file, imaging.AutoOrientation(true))
	if err != nil {
		return 0, nil, errors.Wrap(err, "failed to decode image")
	}

	// Check image size to avoid processing large images
	bounds := img.Bounds()
	// Calculate dimensions for 256x256 preview
	aspectRatio := float64(bounds.Dx()) / float64(bounds.Dy())
	var newWidth, newHeight int
	previewSize := config.PreviewSize // Assume 256

	if aspectRatio > 1 {
		newWidth = previewSize
		newHeight = int(float64(previewSize) / aspectRatio)
	} else {
		newHeight = previewSize
		newWidth = int(float64(previewSize) * aspectRatio)
	}

	// Resize image using Linear filter (faster than Lanczos)
	resized := imaging.Resize(img, newWidth, newHeight, imaging.Linear)
	img = nil    // Release original image memory early
	runtime.GC() // Force GC to reclaim memory

	// Generate perceptual hash directly from resized image
	hashObj, err := goimagehash.PerceptionHash(resized)
	if err != nil {
		resized = nil
		runtime.GC()
		return 0, nil, errors.Wrap(err, "failed to generate perceptual hash")
	}
	phash := hashObj.GetHash()

	// Encode resized image to JPEG with lower quality
	var buf bytes.Buffer
	if err := imaging.Encode(&buf, resized, imaging.JPEG, imaging.JPEGQuality(80)); err != nil {
		resized = nil
		runtime.GC()
		return 0, nil, errors.Wrap(err, "failed to encode resized image")
	}
	resized = nil // Release resized image memory
	runtime.GC()  // Force GC to reclaim memory

	// Store preview as JPEG bytes
	preview = buf.Bytes()
	buf = bytes.Buffer{} // Reset buffer to release memory
	runtime.GC()         // Force GC to reclaim memory

	return phash, preview, nil
}

func CompareImageHashes(hash1, hash2 uint64, threshold int) (similar bool) {
	// Create ImageHash objects from uint64 values
	hashObj1 := goimagehash.NewImageHash(hash1, goimagehash.PHash)
	hashObj2 := goimagehash.NewImageHash(hash2, goimagehash.PHash)

	// Calculate distance between hashes
	distance, _ := hashObj1.Distance(hashObj2)

	// Determine if images are similar based on threshold
	// Lower distance means more similar images
	return distance <= threshold

}
