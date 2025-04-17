// types.go
package db

import (
	"github.com/vitali-fedulov/images4"
	"time"
)

// FileInfo represents metadata for a single file
type FileInfo struct {
	ID        int
	Name      string
	Size      int64
	Extension string
	Path      string        `storm:"index"`
	Hash      string        `storm:"index"`
	Icon      images4.IconT `storm:"index"`
	ModTime   time.Time     `storm:"index"`
	IsDelete  bool
}
