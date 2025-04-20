package models

import "time"

type SystemInfo struct {
	ID           string `storm:"id"`
	LastScanTime time.Time

	FileStat FileDistribution
}
