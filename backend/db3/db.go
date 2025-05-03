package db3

import (
	"fmt"
	"goclean/config"
	"os"
	"path/filepath"
	"sync"
)

// 单例模式相关变量
var (
	fileDBInstance *DB
	once           sync.Once
	defaultDBPath  = filepath.Join(config.GocleanPath, config.DefaultDBFile)
)

// GetDB 获取单例 DB 实例
func GetDB() *DB {
	once.Do(func() {
		var err error
		fileDBInstance, err = NewFileDB(defaultDBPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to initialize DB: %v\n", err)
			os.Exit(1)
		}
	})
	return fileDBInstance
}
