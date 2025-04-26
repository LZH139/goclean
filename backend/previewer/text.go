package previewer

import (
	"bufio"
	"bytes"
	"fmt"
	"goclean/config"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/ianaindex"
	"golang.org/x/text/transform"
	"io"
	"os"
	"unicode/utf8"
)

// readPlainText reads a text file up to config.MaxTextLines and returns its content as a UTF-8 string.
// It detects and converts non-UTF-8 encodings to UTF-8, optimized for low-memory embedded systems.
func readPlainText(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("open file: %w", err)
	}
	defer file.Close()

	// Read a small portion of the file to detect encoding
	header := make([]byte, 512) // Read up to 512 bytes for encoding detection
	n, err := file.Read(header)
	if err != nil && err != io.EOF {
		return "", fmt.Errorf("read header: %w", err)
	}
	header = header[:n]

	// Detect encoding
	enc := detectEncoding(header)
	if enc == nil {
		enc = encoding.Nop // Assume UTF-8 if detection fails
	}

	// Reset file to start
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", fmt.Errorf("seek to start: %w", err)
	}

	// Create a transforming reader to convert to UTF-8
	reader := transform.NewReader(file, enc.NewDecoder())
	scanner := bufio.NewScanner(reader)
	// 设置缓冲区为 2MB
	const maxCapacity = 2 * 1024 * 1024 // 2MB
	scanner.Buffer(make([]byte, maxCapacity), maxCapacity)

	var buffer bytes.Buffer
	lineCount := 0
	for scanner.Scan() && lineCount < config.MaxTextLines {
		if lineCount > 0 {
			buffer.WriteByte('\n')
		}
		line := scanner.Bytes()
		if !utf8.Valid(line) {
			return "", fmt.Errorf("invalid UTF-8 in line %d", lineCount+1)
		}
		buffer.Write(line)
		lineCount++
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("scan error: %w", err)
	}

	return buffer.String(), nil
}

// detectEncoding attempts to detect the file's encoding based on the header.
// Returns nil if detection fails, indicating UTF-8 as a fallback.
func detectEncoding(header []byte) encoding.Encoding {
	// Simple BOM-based detection for common encodings
	if len(header) >= 2 {
		if header[0] == 0xFE && header[1] == 0xFF {
			return encoding.Nop // UTF-16 BE (not directly supported, fallback)
		}
		if header[0] == 0xFF && header[1] == 0xFE {
			return encoding.Nop // UTF-16 LE (not directly supported, fallback)
		}
	}
	if len(header) >= 3 && header[0] == 0xEF && header[1] == 0xBB && header[2] == 0xBF {
		return encoding.Nop // UTF-8 BOM
	}

	// Try common encodings like GB18030 (superset of GBK/GB2312) or Windows-1252
	encs := []string{"gb18030", "windows-1252"}
	for _, name := range encs {
		enc, err := ianaindex.IANA.Encoding(name)
		if err == nil && enc != nil {
			// Test if the header can be decoded
			decoder := enc.NewDecoder()
			_, _, err := decoder.Transform(make([]byte, len(header)), header, true)
			if err == nil {
				return enc
			}
		}
	}

	return nil // Fallback to UTF-8
}
