// boltdb.go
package db

import (
	"fmt"
	"sync"

	"github.com/asdine/storm/v3"
	"goclean/models"
)

const (
	defaultDBFile  = "goclean.db"
	fileInfoBucket = "FileInfo"
)

const SystemInfoId = "system_info"

// StormDB wraps the Storm database instance
type StormDB struct {
	db *storm.DB
}

// singleton instance
var instance *StormDB
var once sync.Once

// GetDB returns the singleton instance of StormDB
func GetDB() (*StormDB, error) {
	var err error
	once.Do(func() {
		instance, err = initStormDB(defaultDBFile)
	})
	if err != nil {
		return nil, fmt.Errorf("failed to initialize database: %w", err)
	}
	return instance, nil
}

// initStormDB initializes the Storm database
func initStormDB(filename string) (*StormDB, error) {
	// Open or create database file
	db, err := storm.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to open database %s: %w", filename, err)
	}

	err = db.Init(&models.FileInfo{})
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to create %s bucket: %w", fileInfoBucket, err)
	}

	err = db.Init(&models.SystemInfo{})
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to create %s bucket: %w", fileInfoBucket, err)
	}

	return &StormDB{
		db: db,
	}, nil
}

// DB returns the underlying Storm database instance
func (s *StormDB) DB() *storm.DB {
	return s.db
}

func (s *StormDB) Clean() error {
	return s.db.Drop(&models.FileInfo{})
}

// Close closes the database connection
func (s *StormDB) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}
