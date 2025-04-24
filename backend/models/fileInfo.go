package models

import (
	"github.com/vitali-fedulov/images4"
	"time"
)

type FileSummary struct {
	ID   string
	Path string
	Hash string
}

type Preview struct {
	Type string `json:"type"`
	Data []byte `json:"data"`
}

type FileInfo struct {
	ID      string `storm:"id"`
	Name    string
	Path    string    `storm:"index"`
	ModTime time.Time `storm:"index"`
	Size    int64     `storm:"index"`
	Type    string
	Preview Preview

	Hash string        `storm:"index"`
	Icon images4.IconT `storm:"index"`

	IsDelete bool
}
