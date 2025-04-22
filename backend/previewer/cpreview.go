package previewer

import (
	"bytes"
	"fmt"
	"github.com/disintegration/imaging"
	"github.com/gabriel-vasile/mimetype"
	"github.com/google/uuid"
	"goclean/config"
	"image"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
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

	// Create temporary output file path
	tempOutput := path + "_temp.jpg"

	// Use ffmpeg command to extract thumbnail
	cmd = exec.Command("ffmpeg",
		"-i", path,
		"-vf", "thumbnail",
		"-frames:v", "1",
		"-f", "image2",
		"-c:v", "mjpeg",
		"-pix_fmt", "yuvj420p",
		"-color_range", "jpeg",
		"-y",                 // Force overwrite output file
		"-loglevel", "error", // Only show error logs
		tempOutput,
	)

	// Capture stderr
	stderrBuf := new(bytes.Buffer)
	cmd.Stderr = stderrBuf

	// Execute ffmpeg command
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ffmpeg error: %v, stderr: %s", err, stderrBuf.String())
	}

	// Read the generated image file
	imgFile, err := os.Open(tempOutput)
	if err != nil {
		return nil, fmt.Errorf("failed to open thumbnail: %v", err)
	}
	defer imgFile.Close()

	// Decode image
	img, _, err := image.Decode(imgFile)
	if err != nil {
		return nil, fmt.Errorf("image decode error: %v", err)
	}

	// Remove temporary file
	os.Remove(tempOutput)

	return compressImage(img)
}

// handlePDFPreview processes PDF files using go-fitz.
func handlePDFPreview(path string) (image.Image, error) {
	// Generate a temporary file path for the output image from pdftoppm
	uniqueID := uuid.New().String()
	tempDir := os.TempDir()
	tempImagePath := filepath.Join(tempDir, uniqueID+".ppm")

	// Run pdftoppm to convert the first page of the PDF to a PPM image
	cmd := exec.Command("pdftoppm", "-f", "1", "-l", "1", "-singlefile", path, tempImagePath[:len(tempImagePath)-4])
	err := cmd.Run()
	if err != nil {
		return nil, fmt.Errorf("pdftoppm failed: %v", err)
	}

	// Open the generated PPM image
	imgFile, err := os.Open(tempImagePath)
	if err != nil {
		os.Remove(tempImagePath) // Clean up temporary file
		return nil, fmt.Errorf("open PPM image failed: %v", err)
	}
	defer imgFile.Close()

	// Decode the PPM image
	img, _, err := image.Decode(imgFile)
	if err != nil {
		os.Remove(tempImagePath) // Clean up temporary file
		return nil, fmt.Errorf("decode PPM image failed: %v", err)
	}

	// Clean up the temporary PPM file
	os.Remove(tempImagePath)

	// Compress the image using the existing compressImage function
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
