package db

import (
	"fmt"
	"path/filepath"
	"sync"

	"goclean/config"
	"goclean/log"
	"goclean/models"
)

// DB 接口定义，适配现有 Cleaner 和 Scanner 方法
type DB interface {
	GetSystemInfo() (*models.SystemInfo, error)
	SaveSystemInfo(*models.SystemInfo) error
	GetFileInfo(id string) (*models.FileInfo, error)
	SaveFileInfos([]*models.FileInfo) error
	DeleteFileInfos([]string) error
	UpdateFileInfoField(id, field string, value interface{}) error
	FindFilesByQuery(query Query) ([]*models.FileInfo, error)
	FindFilesByIDs(ids []string) ([]*models.FileInfo, error)
	GetAllFileInfos() ([]*models.FileInfo, error)
	Close() error
}

var (
	dbInstance DB
	once       sync.Once
)

// GetDB 获取数据库单例实例
func GetDB() (DB, error) {
	if dbInstance == nil {
		once.Do(func() {
			dbPath := filepath.Join(config.GocleanPath, config.DefaultDBFile)
			var err error
			dbInstance, err = NewBoltDB(dbPath)
			if err != nil {
				log.Logger.Error().Err(err).Msg("Failed to initialize bolt db")
				return
			}
			log.Logger.Info().Str("db_path", dbPath).Msg("Initialized bolt db")
		})
		if dbInstance == nil {
			return nil, fmt.Errorf("failed to initialize bolt db")
		}
	}
	return dbInstance, nil
}

// CloseDB 关闭数据库单例实例
func CloseDB() error {
	if dbInstance != nil {
		err := dbInstance.Close()
		if err != nil {
			log.Logger.Error().Err(err).Msg("Failed to close bolt db")
			return err
		}
		dbInstance = nil
		log.Logger.Info().Msg("Closed bolt db")
	}
	return nil
}
