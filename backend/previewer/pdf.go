package previewer

import (
	"bytes"
	"context"
	"fmt"
	"github.com/pkg/errors"
	"image"
	"image/jpeg"
	"io"
	"os/exec"
	"time"
)

// readPdf converts the first page of a PDF to a JPEG image using streaming.
func readPdf(pdfPath string) (image.Image, error) {
	// Try first page, fallback to second if fails
	for _, page := range []string{"1", "2"} {
		img, err := tryConvertPage(pdfPath, page)
		if err == nil {
			return img, nil
		}
		fmt.Printf("Failed to convert page %s: %v\n", page, err)
	}
	return nil, errors.New("failed to convert both page 1 and 2")
}

// tryConvertPage attempts to convert a specific page to JPEG using streaming.
func tryConvertPage(pdfPath, page string) (image.Image, error) {
	// Create context with timeout (3 seconds)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// Execute pdftoppm command with streaming output
	cmd := exec.CommandContext(ctx, "pdftoppm", "-f", page, "-l", page, "-jpeg", "-r", "72", "-jpegopt", "quality=50", "-singlefile", pdfPath)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, errors.Wrap(err, "failed to create stdout pipe")
	}

	// Start the command
	if err := cmd.Start(); err != nil {
		return nil, errors.Wrap(err, "failed to start pdftoppm")
	}

	// Read and decode JPEG from stdout
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, stdout); err != nil {
		return nil, errors.Wrap(err, "failed to read pdftoppm output")
	}

	// Wait for command to finish
	if err := cmd.Wait(); err != nil {
		return nil, errors.Wrap(err, "pdftoppm command failed")
	}

	// Decode JPEG from buffer
	img, err := jpeg.Decode(&buf)
	if err != nil {
		return nil, errors.Wrap(err, "failed to decode JPEG")
	}

	return img, nil
}
