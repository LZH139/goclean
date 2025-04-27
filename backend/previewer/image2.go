package previewer

import (
	"github.com/disintegration/imaging"
	"github.com/pkg/errors"
	"image"
	"os"
)

func readImage(filePath string) (image.Image, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, errors.Wrap(err, "failed to open image file")
	}
	defer file.Close()

	// Decode and resize image in memory (supports WebP, JPEG, PNG, GIF, BMP, TIFF)
	img, err := imaging.Decode(file, imaging.AutoOrientation(true))
	if err != nil {
		return nil, errors.Wrap(err, "failed to decode image")
	}

	return img, nil

}
