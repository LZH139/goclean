package utils

import (
	"goclean/models"
)

func CalculateTotalSize(files []*models.FileInfo) int64 {
	var total int64
	for _, file := range files {
		total += file.Size
	}
	return total
}
