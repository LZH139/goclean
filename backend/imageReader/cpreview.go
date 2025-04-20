package imageReader

import (
	"bytes"
	"fmt"
	"github.com/disintegration/imaging"
	"github.com/gabriel-vasile/mimetype"
	"github.com/gen2brain/go-fitz"
	ffmpeg "github.com/u2takey/ffmpeg-go"
	"goclean/config"
	"image"
	"image/jpeg"
	"os"
	"os/exec"
)

// ClearPreview generates a clear preview image for images, videos, or PDFs.
func ClearPreview(path string) (image.Image, error) {
	// Detect MIME type of the file
	mtype, err := mimetype.DetectFile(path)
	if err != nil {
		return nil, fmt.Errorf("detect MIME type failed: %v", err)
	}

	switch {
	case mtype.Is("image/jpeg"), mtype.Is("image/png"), mtype.Is("image/gif"), mtype.Is("image/bmp"):
		return handleImagePreview(path)
	case mtype.Is("video/mp4"), mtype.Is("video/x-msvideo"), mtype.Is("video/x-matroska"), mtype.Is("video/quicktime"):
		return handleVideoPreview(path)
	case mtype.Is("application/pdf"):
		return handlePDFPreview(path)
	default:
		return nil, fmt.Errorf("unsupported file type: %s", mtype.String())
	}
}

// handleImagePreview processes image files.
func handleImagePreview(path string) (image.Image, error) {
	img, err := imaging.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open image failed: %v", err)
	}

	return compressImage(img)
}

// handleVideoPreview processes video files using ffmpeg.
func handleVideoPreview(path string) (image.Image, error) {
	// Verify file existence
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, fmt.Errorf("file does not exist: %s", path)
	}

	// Use ffprobe to check file validity
	cmd := exec.Command("ffprobe", "-show_streams", path)
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("invalid video file: %v", err)
	}

	// Extract thumbnail using ffmpeg
	buf := bytes.NewBuffer(nil)
	stderrBuf := new(bytes.Buffer)

	err := ffmpeg.Input(path, ffmpeg.KwArgs{
		"format":          "mp4",
		"ignore_editlist": 1,
	}).
		Filter("thumbnail", ffmpeg.Args{}).
		Output("pipe:", ffmpeg.KwArgs{
			"vframes":     1,
			"format":      "image2",
			"vcodec":      "mjpeg",
			"update":      1,
			"pix_fmt":     "yuvj420p",
			"color_range": "jpeg",
		}).
		GlobalArgs("-err_detect", "ignore_err").
		GlobalArgs("-loglevel", "error").
		WithOutput(buf).
		WithErrorOutput(stderrBuf).
		OverWriteOutput().
		Run()

	if err != nil {
		return nil, fmt.Errorf("ffmpeg error: %v, stderr: %s", err, stderrBuf.String())
	}

	img, _, err := image.Decode(buf)
	if err != nil {
		return nil, fmt.Errorf("image decode error: %v", err)
	}

	return compressImage(img)
}

// handlePDFPreview processes PDF files using go-fitz.
func handlePDFPreview(path string) (image.Image, error) {
	doc, err := fitz.New(path)
	if err != nil {
		return nil, fmt.Errorf("open PDF failed: %v", err)
	}
	defer doc.Close()

	img, err := doc.Image(0) // Get first page
	if err != nil {
		return nil, fmt.Errorf("extract PDF image failed: %v", err)
	}

	return compressImage(img)
}

// compressImage resizes and compresses the image to fit within size constraints.
func compressImage(img image.Image) (image.Image, error) {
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

	// Dynamically adjust JPEG quality to meet file size limit
	var buf bytes.Buffer
	quality := config.InitJPEGQuality

	for {
		buf.Reset()
		err := jpeg.Encode(&buf, compressedImg, &jpeg.Options{Quality: quality})
		if err != nil {
			return nil, fmt.Errorf("jpeg encode failed: %v", err)
		}

		if buf.Len() <= config.MaxFileSize || quality <= 5 {
			break
		}

		quality -= 5
		if quality < 1 {
			quality = 1
		}
	}

	// Decode the compressed JPEG back to image.Image
	finalImg, err := jpeg.Decode(&buf)
	if err != nil {
		return nil, fmt.Errorf("jpeg decode failed: %v", err)
	}

	return finalImg, nil
}
