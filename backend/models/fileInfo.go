package models

import "time"

type FileInfo struct {
	Name    string
	Path    string
	Size    int64
	ModTime time.Time
	Hash    string
}
