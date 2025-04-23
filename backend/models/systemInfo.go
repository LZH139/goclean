package models

import "time"

type SystemInfo struct {
	ID           string `storm:"id"`
	LastScanTime time.Time

	FileStat FileDistribution
}

type FileDistribution struct {
	Files           int               `json:"files"`
	SizeInBytes     int64             `json:"sizeInBytes"`
	FileTypePieData []FileTypePieData `json:"fileTypePieData"`
}

type FileTypePieData struct {
	Extension   string  `json:"extension"`
	Files       int     `json:"files"`
	Percentage  float64 `json:"percentage"`
	SizeInBytes int64   `json:"sizeInBytes"`
}
