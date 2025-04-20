package utils

import (
	"goclean/log"
	"goclean/models"
	"io/fs"
	"path/filepath"
)

func CalculateTotalSize(files []models.FileInfo) int64 {
	var total int64
	for _, file := range files {
		total += file.Size
	}
	return total
}

func CountFiles(path string) (int64, error) {
	count := int64(0)
	err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			log.Logger.Error().Err(err).Str("path", p).Msg("Error during file count")
			return nil
		}
		if !d.IsDir() {
			count++
		}
		return nil
	})
	log.Logger.Info().Str("path", path).Int64("total_files", count).Msg("Completed file count")
	return count, err
}
