package db

import (
	"fmt"
	"goclean/config"
	"os"
	"path"
	"path/filepath"
	"sync"

	"github.com/asdine/storm/v3"
	"goclean/models"
)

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
		instance, err = initStormDB(path.Join(config.GocleanPath, config.DefaultDBFile))
	})
	if err != nil {
		return nil, fmt.Errorf("failed to initialize database: %w", err)
	}
	return instance, nil
}

// initStormDB initializes the Storm database
func initStormDB(filename string) (*StormDB, error) {
	// Ensure the directory exists
	dir := filepath.Dir(filename)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create database directory %s: %w", dir, err)
	}

	// Open or create database file
	db, err := storm.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to open database %s: %w", filename, err)
	}

	err = db.Init(&models.FileInfo{})
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to create models.FileInfo{} bucket: %w", err)
	}

	err = db.Init(&models.SystemInfo{})
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to create models.FileInfo{} bucket: %w", err)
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
