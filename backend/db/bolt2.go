package db

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/corona10/goimagehash"
	bolt "go.etcd.io/bbolt"
)

// 常量定义
const (
	MB           = 1024 * 1024
	GB           = 1024 * MB
	TB           = 1024 * GB
	BatchSize    = 1000 // 每次批量处理的文件数
	MaxWorkers   = 4    // 最大并发 Goroutine 数
	SimThreshold = 5    // 图像相似性阈值
)

// FileInfo 结构体
type FileInfo struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	ModTime  time.Time `json:"mod_time"`
	Size     int64     `json:"size"`
	Type     string    `json:"type"`
	Preview  Preview   `json:"preview"`
	Hash     string    `json:"hash"`
	Icon     uint64    `json:"icon"`
	IsDelete bool      `json:"is_delete"`
}

type Preview struct {
	Type string `json:"type"`
	Data []byte `json:"data"`
}

// FileDB 数据库管理结构
type FileDB struct {
	db *bolt.DB
}

// NewFileDB 初始化数据库
func NewFileDB(path string) (*FileDB, error) {
	db, err := bolt.Open(path, 0600, &bolt.Options{Timeout: 1 * time.Second})
	if err != nil {
		return nil, err
	}

	// 创建必要的 buckets
	err = db.Update(func(tx *bolt.Tx) error {
		buckets := []string{
			"Files", "HashIndex", "IconIndex", "SizeIndex", "TypeIndex", "IsDeleteIndex", "Metadata",
		}
		for _, bucket := range buckets {
			_, err := tx.CreateBucketIfNotExists([]byte(bucket))
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		db.Close()
		return nil, err
	}

	return &FileDB{db: db}, nil
}

// Close 关闭数据库
func (fdb *FileDB) Close() error {
	return fdb.db.Close()
}

// InsertFile 插入或更新文件信息
func (fdb *FileDB) InsertFile(f *FileInfo) error {
	return fdb.db.Update(func(tx *bolt.Tx) error {
		// 序列化 FileInfo
		data, err := json.Marshal(f)
		if err != nil {
			return err
		}

		// 存储主数据
		files := tx.Bucket([]byte("Files"))
		if err := files.Put([]byte(f.ID), data); err != nil {
			return err
		}

		// 更新索引
		if err := fdb.updateIndex(tx, "HashIndex", []byte(f.Hash), f.ID); err != nil {
			return err
		}
		if err := fdb.updateIndex(tx, "TypeIndex", []byte(f.Type), f.ID); err != nil {
			return err
		}
		if err := fdb.updateIndex(tx, "IsDeleteIndex", []byte(fmt.Sprintf("%v", f.IsDelete)), f.ID); err != nil {
			return err
		}

		// Icon 索引
		iconBytes := make([]byte, 8)
		binary.BigEndian.PutUint64(iconBytes, f.Icon)
		if err := fdb.updateIndex(tx, "IconIndex", iconBytes, f.ID); err != nil {
			return err
		}

		// Size 索引（按分组存储）
		sizeGroup := getSizeGroup(f.Size)
		if err := fdb.updateIndex(tx, "SizeIndex", []byte(sizeGroup), f.ID); err != nil {
			return err
		}

		return nil
	})
}

// updateIndex 更新索引
func (fdb *FileDB) updateIndex(tx *bolt.Tx, bucketName string, key []byte, id string) error {
	bucket := tx.Bucket([]byte(bucketName))
	idsData := bucket.Get(key)
	var ids []string
	if idsData != nil {
		if err := json.Unmarshal(idsData, &ids); err != nil {
			return err
		}
	}
	if !contains(ids, id) {
		ids = append(ids, id)
	}
	idsData, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	return bucket.Put(key, idsData)
}

// contains 检查切片是否包含某个元素
func contains(slice []string, item string) bool {
	for _, v := range slice {
		if v == item {
			return true
		}
	}
	return false
}

// getSizeGroup 根据文件大小返回分组
func getSizeGroup(size int64) string {
	switch {
	case size > 1*TB:
		return ">1TB"
	case size > 500*GB:
		return ">500GB"
	case size > 100*GB:
		return ">100GB"
	case size > 10*GB:
		return ">10GB"
	case size > 1*GB:
		return ">1GB"
	case size > 500*MB:
		return ">500MB"
	case size > 100*MB:
		return ">100MB"
	case size > 50*MB:
		return ">50MB"
	default:
		return "<50MB"
	}
}

// FindDuplicateFilesByHash 按 Hash 查找重复文件
func (fdb *FileDB) FindDuplicateFilesByHash() (map[string][]FileInfo, error) {
	result := make(map[string][]FileInfo)
	err := fdb.db.View(func(tx *bolt.Tx) error {
		hashBucket := tx.Bucket([]byte("HashIndex"))
		return hashBucket.ForEach(func(hash, idsData []byte) error {
			var ids []string
			if err := json.Unmarshal(idsData, &ids); err != nil {
				return err
			}
			if len(ids) > 1 { // 只有重复文件才加入结果
				var files []FileInfo
				for _, id := range ids {
					file, err := fdb.getFileByID(tx, id)
					if err != nil {
						return err
					}
					files = append(files, *file)
				}
				result[string(hash)] = files
			}
			return nil
		})
	})
	return result, err
}

// FindSimilarFilesByIcon 按 Icon 查找相似文件
func (fdb *FileDB) FindSimilarFilesByIcon() ([][]FileInfo, error) {
	var groups [][]FileInfo
	processed := make(map[string]bool)

	err := fdb.db.View(func(tx *bolt.Tx) error {
		iconBucket := tx.Bucket([]byte("IconIndex"))
		var allIcons []struct {
			hash uint64
			ids  []string
		}

		// 收集所有 Icon 和对应的文件 ID
		err := iconBucket.ForEach(func(iconBytes, idsData []byte) error {
			hash := binary.BigEndian.Uint64(iconBytes)
			var ids []string
			if err := json.Unmarshal(idsData, &ids); err != nil {
				return err
			}
			allIcons = append(allIcons, struct {
				hash uint64
				ids  []string
			}{hash, ids})
			return nil
		})
		if err != nil {
			return err
		}

		// 并行比较相似性
		var mu sync.Mutex
		var wg sync.WaitGroup
		worker := make(chan struct{}, MaxWorkers)

		for i, icon1 := range allIcons {
			for j := i + 1; j < len(allIcons); j++ {
				icon2 := allIcons[j]
				if CompareImageHashes(icon1.hash, icon2.hash, SimThreshold) {
					wg.Add(1)
					worker <- struct{}{}
					go func(ids1, ids2 []string) {
						defer wg.Done()
						defer func() { <-worker }()

						var group []FileInfo
						for _, id := range append(ids1, ids2...) {
							if processed[id] {
								continue
							}
							file, err := fdb.getFileByID(tx, id)
							if err != nil {
								return
							}
							group = append(group, *file)
							processed[id] = true
						}
						if len(group) > 1 {
							mu.Lock()
							groups = append(groups, group)
							mu.Unlock()
						}
					}(icon1.ids, icon2.ids)
				}
			}
		}
		wg.Wait()
		return nil
	})

	return groups, err
}

// CompareImageHashes 比较图像哈希
func CompareImageHashes(hash1, hash2 uint64, threshold int) bool {
	hashObj1 := goimagehash.NewImageHash(hash1, goimagehash.PHash)
	hashObj2 := goimagehash.NewImageHash(hash2, goimagehash.PHash)
	distance, _ := hashObj1.Distance(hashObj2)
	return distance <= threshold
}

// FindFileByID 按 ID 查找文件
func (fdb *FileDB) FindFileByID(id string) (*FileInfo, error) {
	var file FileInfo
	err := fdb.db.View(func(tx *bolt.Tx) error {
		f, err := fdb.getFileByID(tx, id)
		if err != nil {
			return err
		}
		file = *f
		return nil
	})
	return &file, err
}

// getFileByID 从事务中获取文件
func (fdb *FileDB) getFileByID(tx *bolt.Tx, id string) (*FileInfo, error) {
	files := tx.Bucket([]byte("Files"))
	data := files.Get([]byte(id))
	if data == nil {
		return nil, fmt.Errorf("file not found: %s", id)
	}
	var file FileInfo
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	return &file, nil
}

// FindDeletedFiles 查找被删除的文件
func (fdb *FileDB) FindDeletedFiles() ([]FileInfo, error) {
	var files []FileInfo
	err := fdb.db.View(func(tx *bolt.Tx) error {
		isDeleteBucket := tx.Bucket([]byte("IsDeleteIndex"))
		idsData := isDeleteBucket.Get([]byte("true"))
		if idsData == nil {
			return nil
		}
		var ids []string
		if err := json.Unmarshal(idsData, &ids); err != nil {
			return err
		}
		for _, id := range ids {
			file, err := fdb.getFileByID(tx, id)
			if err != nil {
				return err
			}
			files = append(files, *file)
		}
		return nil
	})
	return files, err
}

// FindLargeFilesBySize 按大小分组查找大文件
func (fdb *FileDB) FindLargeFilesBySize() (map[string][]FileInfo, error) {
	result := make(map[string][]FileInfo)
	groups := []string{">1TB", ">500GB", ">100GB", ">10GB", ">1GB", ">500MB", ">100MB", ">50MB"}

	err := fdb.db.View(func(tx *bolt.Tx) error {
		sizeBucket := tx.Bucket([]byte("SizeIndex"))
		for _, group := range groups {
			idsData := sizeBucket.Get([]byte(group))
			if idsData == nil {
				continue
			}
			var ids []string
			if err := json.Unmarshal(idsData, &ids); err != nil {
				return err
			}
			var files []FileInfo
			for _, id := range ids {
				file, err := fdb.getFileByID(tx, id)
				if err != nil {
					return err
				}
				files = append(files, *file)
			}
			result[group] = files
		}
		return nil
	})
	return result, err
}

// FindFilesByType 按类型查找文件
func (fdb *FileDB) FindFilesByType(fileType string) ([]FileInfo, error) {
	var files []FileInfo
	err := fdb.db.View(func(tx *bolt.Tx) error {
		typeBucket := tx.Bucket([]byte("TypeIndex"))
		idsData := typeBucket.Get([]byte(fileType))
		if idsData == nil {
			return nil
		}
		var ids []string
		if err := json.Unmarshal(idsData, &ids); err != nil {
			return err
		}
		for _, id := range ids {
			file, err := fdb.getFileByID(tx, id)
			if err != nil {
				return err
			}
			files = append(files, *file)
		}
		return nil
	})
	return files, err
}

// IterateFiles 分批遍历所有文件
func (fdb *FileDB) IterateFiles(batchHandler func([]FileInfo) error) error {
	return fdb.db.View(func(tx *bolt.Tx) error {
		filesBucket := tx.Bucket([]byte("Files"))
		cursor := filesBucket.Cursor()

		var batch []FileInfo
		for k, v := cursor.First(); k != nil; k, v = cursor.Next() {
			var file FileInfo
			if err := json.Unmarshal(v, &file); err != nil {
				return err
			}
			batch = append(batch, file)

			if len(batch) >= BatchSize {
				if err := batchHandler(batch); err != nil {
					return err
				}
				batch = nil
			}
		}

		if len(batch) > 0 {
			if err := batchHandler(batch); err != nil {
				return err
			}
		}
		return nil
	})
}

func main() {
	// 示例用法
	db, err := NewFileDB("files.db")
	if err != nil {
		panic(err)
	}
	defer db.Close()

	// 插入示例文件
	file := &FileInfo{
		ID:       "1",
		Name:     "test.jpg",
		Path:     "/path/to/test.jpg",
		ModTime:  time.Now(),
		Size:     2 * GB,
		Type:     "image/jpeg",
		Preview:  Preview{Type: "thumbnail", Data: []byte{}},
		Hash:     "abc123",
		Icon:     123456789,
		IsDelete: false,
	}
	if err := db.InsertFile(file); err != nil {
		panic(err)
	}

	// 查询重复文件
	duplicates, err := db.FindDuplicateFilesByHash()
	if err != nil {
		panic(err)
	}
	for hash, files := range duplicates {
		fmt.Printf("Hash: %s, Files: %v\n", hash, files)
	}

	// 查询相似文件
	similar, err := db.FindSimilarFilesByIcon()
	if err != nil {
		panic(err)
	}
	for i, group := range similar {
		fmt.Printf("Similar Group %d: %v\n", i, group)
	}

	// 遍历所有文件
	err = db.IterateFiles(func(batch []FileInfo) error {
		for _, file := range batch {
			fmt.Printf("File: %v\n", file)
		}
		return nil
	})
	if err != nil {
		panic(err)
	}
}
