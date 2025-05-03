package db

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"github.com/pkg/errors"
	"github.com/vmihailenco/msgpack/v5"
	"goclean/utils"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/corona10/goimagehash"
	bolt "go.etcd.io/bbolt"
	"goclean/config"
	"goclean/models"
)

// 常量定义
const (
	MB           = 1024 * 1024
	GB           = 1024 * MB
	TB           = 1024 * GB
	BatchSize    = 5000 // 优化为较小的批次，适合嵌入式
	SimThreshold = 10   // 图像相似性阈值
	IDLength     = 4    // 假设 ID 为 UUID，固定长度
)

var (
	MaxWorkers = runtime.NumCPU()

	ErrFileNotFound       = errors.New("file not found")
	ErrSystemInfoNotFound = errors.New("system info not found")
	ErrPathNotFound       = errors.New("file path not found")
)

// DB 数据库管理结构
type DB struct {
	db        *bolt.DB
	batchSize int
}

// NewFileDB 初始化数据库
func NewFileDB(path string) (*DB, error) {
	db, err := bolt.Open(path, 0600, &bolt.Options{Timeout: 1 * time.Second})
	if err != nil {
		return nil, err
	}

	// 创建必要的 buckets
	err = db.Update(func(tx *bolt.Tx) error {
		buckets := []string{
			"Files",
			"HashIndex",
			"IconIndex",
			"SizeIndex",
			"TypeIndex",
			"IsDeleteIndex",
			"SystemInfo",
			"PathIndex",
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

	return &DB{
		db:        db,
		batchSize: BatchSize,
	}, nil
}

// GetSystemInfo 获取 SystemInfo
func (fdb *DB) GetSystemInfo() (*models.SystemInfo, error) {
	var systemInfo models.SystemInfo
	err := fdb.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte("SystemInfo"))
		data := bucket.Get([]byte(config.SystemInfoId))
		if data == nil {
			return ErrSystemInfoNotFound
		}
		return json.Unmarshal(data, &systemInfo)
	})
	return &systemInfo, err
}

// SaveSystemInfo 保存 SystemInfo
func (fdb *DB) SaveSystemInfo(systemInfo *models.SystemInfo) error {
	data, err := json.Marshal(systemInfo)
	if err != nil {
		return err
	}
	return fdb.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte("SystemInfo"))
		return bucket.Put([]byte(systemInfo.ID), data)
	})
}

// Close 关闭数据库
func (fdb *DB) Close() error {
	return fdb.db.Close()
}

// InsertFiles 仅插入文件信息到主桶，不构建索引
func (fdb *DB) InsertFiles(files []*models.FileInfo) error {
	return fdb.db.Update(func(tx *bolt.Tx) error {
		filesBucket := tx.Bucket([]byte("Files"))
		for _, f := range files {
			data, err := msgpack.Marshal(f)
			if err != nil {
				return fmt.Errorf("failed to encode file info: %w", err)
			}

			// 只存储主数据，不更新索引
			if err := filesBucket.Put(utils.Uint32ToBytes(f.ID), data); err != nil {
				return err
			}
		}
		return nil
	})
}

// BuildAllIndexes 为所有文件构建索引
func (fdb *DB) BuildAllIndexes() error {
	return fdb.IterateFiles(func(batch []models.FileInfo) error {
		err := fdb.db.Update(func(tx *bolt.Tx) error {
			// 对每个批次中的文件构建所有索引
			for _, f := range batch {

				fmt.Println("f.Hash", f.Hash, f.ID)
				// 更新索引（使用二进制格式）
				if err := fdb.updateIndex(tx, "HashIndex", utils.Uint64ToBytes(f.Hash), f.ID); err != nil {
					return err
				}

				fmt.Println("f.Type", f.Type, f.ID)
				if err := fdb.updateIndex(tx, "TypeIndex", []byte(f.Type), f.ID); err != nil {
					return err
				}
				isDeleteKey := []byte{0}
				if f.IsDelete {
					isDeleteKey = []byte{1}
				}
				if err := fdb.updateIndex(tx, "IsDeleteIndex", isDeleteKey, f.ID); err != nil {
					return err
				}

				fmt.Println("f.Icon", f.Icon, f.ID)
				// Icon 索引
				iconBytes := make([]byte, 8)
				binary.BigEndian.PutUint64(iconBytes, f.Icon)
				if err := fdb.updateIndex(tx, "IconIndex", iconBytes, f.ID); err != nil {
					return err
				}

				// Size 索引
				sizeGroup := getSizeGroup(f.Size)
				fmt.Println("f.Size", f.Size, sizeGroup)
				if err := fdb.updateIndex(tx, "SizeIndex", []byte(sizeGroup), f.ID); err != nil {
					return err
				}

				fmt.Println("PathIndex", f.Path)
				// Path 索引
				if err := fdb.updateIndex(tx, "PathIndex", []byte(f.Path), f.ID); err != nil {
					return fmt.Errorf("failed to update path index: %w", err)
				}
			}
			return nil
		})

		if err != nil {
			return err
		}

		return nil
	})
}

// updateIndex 更新索引，使用二进制存储
func (fdb *DB) updateIndex(tx *bolt.Tx, bucketName string, keyPart []byte, id uint32) error {
	bucket := tx.Bucket([]byte(bucketName))
	if bucket == nil {
		return bolt.ErrBucketNotFound
	}

	idBytes := utils.Uint32ToBytes(id)
	compositeKey := make([]byte, len(keyPart)+IDLength)
	copy(compositeKey[:len(keyPart)], keyPart)
	copy(compositeKey[len(keyPart):], idBytes)
	return bucket.Put(compositeKey, nil) // 值存空或1字节标记
}

func (fdb *DB) deleteFromIndex(bucket *bolt.Bucket, keyPart []byte, id uint32) error {
	idBytes := utils.Uint32ToBytes(id)
	compositeKey := make([]byte, len(keyPart)+IDLength)
	copy(compositeKey[:len(keyPart)], keyPart)
	copy(compositeKey[len(keyPart):], idBytes)

	return bucket.Delete(compositeKey)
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

// FindFileByPath 按路径查找文件
func (fdb *DB) FindFileByPath(path string) (*models.FileInfo, error) {
	var file *models.FileInfo
	err := fdb.db.View(func(tx *bolt.Tx) error {
		pathBucket := tx.Bucket([]byte("PathIndex"))
		cursor := pathBucket.Cursor()
		prefix := []byte(path)
		k, _ := cursor.Seek(prefix)
		if k == nil || !bytes.HasPrefix(k, prefix) || len(k) != len(path)+IDLength {
			return ErrPathNotFound
		}
		id := k[len(path):]
		f, err := fdb.getFileByID(tx, id)
		if err != nil {
			return err
		}
		file = f
		return nil
	})
	return file, err
}

// FindDuplicateFilesByHash 按 Hash 查找重复文件
func (fdb *DB) FindDuplicateFilesByHash() (map[string][]models.FileInfo, error) {
	result := make(map[string][]models.FileInfo)
	err := fdb.db.View(func(tx *bolt.Tx) error {
		hashBucket := tx.Bucket([]byte("HashIndex"))
		cursor := hashBucket.Cursor()

		// 临时存储当前 hash 和其文件
		var currentHash []byte
		var files []models.FileInfo

		for k, _ := cursor.First(); k != nil; k, _ = cursor.Next() {
			// 提取 hash 和 id
			if len(k) != 8+IDLength {
				continue // 跳过无效键
			}
			hash := k[:len(k)-IDLength]
			id := k[len(k)-IDLength:]

			// 如果 hash 变了，检查上一个 hash 是否有重复
			if currentHash != nil && !bytes.Equal(hash, currentHash) {
				if len(files) > 1 {
					result[string(currentHash)] = files
				}
				files = nil
			}

			// 获取文件
			file, err := fdb.getFileByID(tx, id)
			if err != nil {
				return err
			}
			files = append(files, *file)
			currentHash = hash
		}

		// 处理最后一个 hash
		if currentHash != nil && len(files) > 1 {
			result[string(currentHash)] = files
		}

		return nil
	})
	return result, err
}

// FindSimilarFilesByIcon 按 Icon 查找相似文件
func (fdb *DB) FindSimilarFilesByIcon() ([][]models.FileInfo, error) {
	// 步骤1：收集所有非零图标哈希及其对应的文件ID
	iconMap := make(map[uint64][][]byte)
	err := fdb.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte("IconIndex"))
		cursor := bucket.Cursor()
		for k, _ := cursor.First(); k != nil; k, _ = cursor.Next() {
			if len(k) != IDLength+8 { // 8字节 iconHash + IDLength
				continue
			}
			iconHash := binary.BigEndian.Uint64(k[:8])
			if iconHash == 0 {
				continue
			}
			iconMap[iconHash] = append(iconMap[iconHash], k[8:])
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("读取图标索引失败: %w", err)
	}

	// 无有效图标时直接返回
	if len(iconMap) == 0 {
		return nil, nil
	}

	// 步骤2：提取哈希列表用于并行比较
	hashes := make([]uint64, 0, len(iconMap))
	for h := range iconMap {
		hashes = append(hashes, h)
	}

	// 步骤3：初始化并查集数据结构
	type dsu struct {
		parent map[uint64]uint64
		rank   map[uint64]int
	}

	// 创建并查集实例
	unionFind := &dsu{
		parent: make(map[uint64]uint64, len(hashes)),
		rank:   make(map[uint64]int, len(hashes)),
	}
	for _, h := range hashes {
		unionFind.parent[h] = h
		unionFind.rank[h] = 1
	}

	// 查找根节点（带路径压缩）
	var find func(uint64) uint64
	find = func(h uint64) uint64 {
		if unionFind.parent[h] != h {
			unionFind.parent[h] = find(unionFind.parent[h])
		}
		return unionFind.parent[h]
	}

	// 合并集合（按秩合并）
	union := func(x, y uint64) {
		rootX := find(x)
		rootY := find(y)
		if rootX == rootY {
			return
		}

		if unionFind.rank[rootX] > unionFind.rank[rootY] {
			unionFind.parent[rootY] = rootX
		} else {
			unionFind.parent[rootX] = rootY
			if unionFind.rank[rootX] == unionFind.rank[rootY] {
				unionFind.rank[rootY]++
			}
		}
	}

	// 步骤4：并行比较哈希相似性
	var (
		pairChan   = make(chan [2]uint64, 1024) // 缓冲相似对通道
		wg         sync.WaitGroup
		currentI   int32 = -1 // 原子计数器
		maxWorkers       = MaxWorkers
	)

	// 创建比较工作池
	for i := 0; i < maxWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				// 动态获取当前处理的基准索引
				i := atomic.AddInt32(&currentI, 1)
				if i >= int32(len(hashes)-1) {
					return
				}

				// 获取当前基准哈希
				baseHash := hashes[i]

				// 比较后续所有哈希
				for j := i + 1; j < int32(len(hashes)); j++ {
					compareHash := hashes[j]

					// 使用SIMD加速比较（假设CompareImageHashes已优化）
					if CompareImageHashes(baseHash, compareHash, SimThreshold) {
						pairChan <- [2]uint64{baseHash, compareHash}
					}
				}
			}
		}()
	}

	// 启动合并协程
	go func() {
		wg.Wait()
		close(pairChan)
	}()

	// 处理相似对进行集合合并
	for pair := range pairChan {
		union(pair[0], pair[1])
	}

	// 步骤5：构建最终分组
	groups := make(map[uint64][]uint64)
	for _, h := range hashes {
		root := find(h)
		groups[root] = append(groups[root], h)
	}

	// 步骤6：收集分组结果（仅保留多文件组）
	var result [][]models.FileInfo
	for _, members := range groups {
		if len(members) < 2 {
			continue // 跳过单文件组
		}

		// 合并所有关联文件ID
		var fileIDs [][]byte
		for _, h := range members {
			fileIDs = append(fileIDs, iconMap[h]...)
		}

		// 分批加载文件信息节省内存
		var fileGroup []models.FileInfo
		batchSize := 50 // 根据内存调整批次大小
		for i := 0; i < len(fileIDs); i += batchSize {
			end := i + batchSize
			if end > len(fileIDs) {
				end = len(fileIDs)
			}

			err := fdb.db.View(func(tx *bolt.Tx) error {
				for _, id := range fileIDs[i:end] {
					file, err := fdb.getFileByID(tx, id)
					if err != nil {
						return fmt.Errorf("获取文件信息失败 %s: %w", id, err)
					}
					fileGroup = append(fileGroup, *file)
				}
				return nil
			})

			if err != nil {
				return nil, fmt.Errorf("加载文件数据失败: %w", err)
			}
		}

		result = append(result, fileGroup)
	}

	return result, nil
}

// CompareImageHashes 比较图像哈希
func CompareImageHashes(hash1, hash2 uint64, threshold int) bool {
	hashObj1 := goimagehash.NewImageHash(hash1, goimagehash.PHash)
	hashObj2 := goimagehash.NewImageHash(hash2, goimagehash.PHash)
	distance, _ := hashObj1.Distance(hashObj2)
	return distance <= threshold
}

// FindFileByID 按 ID 查找文件
func (fdb *DB) FindFileByID(id uint32) (*models.FileInfo, error) {
	var file models.FileInfo
	err := fdb.db.View(func(tx *bolt.Tx) error {
		f, err := fdb.getFileByID(tx, utils.Uint32ToBytes(id))
		if err != nil {
			return err
		}
		file = *f
		return nil
	})
	return &file, err
}

// getFileByID 从事务中获取文件
func (fdb *DB) getFileByID(tx *bolt.Tx, id []byte) (*models.FileInfo, error) {
	files := tx.Bucket([]byte("Files"))
	data := files.Get(id)
	if data == nil {
		return nil, ErrFileNotFound
	}
	var file models.FileInfo
	if err := msgpack.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("failed to decode file info: %w", err)
	}
	return &file, nil
}

// FindDeletedFiles 查找被删除的文件
func (fdb *DB) FindDeletedFiles() ([]models.FileInfo, error) {
	var files []models.FileInfo
	err := fdb.db.View(func(tx *bolt.Tx) error {
		isDeleteBucket := tx.Bucket([]byte("IsDeleteIndex"))
		cursor := isDeleteBucket.Cursor()
		prefix := []byte{1} // isDelete = 1
		for k, _ := cursor.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, _ = cursor.Next() {
			if len(k) != 1+IDLength {
				continue
			}
			file, err := fdb.getFileByID(tx, k[1:])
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
func (fdb *DB) FindLargeFilesBySize() (map[string][]models.FileInfo, error) {
	result := make(map[string][]models.FileInfo)
	groups := []string{">1TB", ">500GB", ">100GB", ">10GB", ">1GB", ">500MB", ">100MB", ">50MB"}

	err := fdb.db.View(func(tx *bolt.Tx) error {
		sizeBucket := tx.Bucket([]byte("SizeIndex"))
		cursor := sizeBucket.Cursor()
		for _, group := range groups {
			prefix := []byte(group)
			var files []models.FileInfo
			for k, _ := cursor.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, _ = cursor.Next() {
				if len(k) != len(group)+IDLength {
					continue
				}
				file, err := fdb.getFileByID(tx, k[len(group):])
				if err != nil {
					return err
				}
				files = append(files, *file)
			}
			if len(files) > 0 {
				result[group] = files
			}
		}
		return nil
	})
	return result, err
}

// FindFilesByType 按类型查找文件
func (fdb *DB) FindFilesByType(fileType string) ([]models.FileInfo, error) {
	var files []models.FileInfo
	err := fdb.db.View(func(tx *bolt.Tx) error {
		typeBucket := tx.Bucket([]byte("TypeIndex"))
		cursor := typeBucket.Cursor()
		prefix := []byte(fileType)
		for k, _ := cursor.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, _ = cursor.Next() {
			if len(k) != len(fileType)+IDLength {
				continue
			}
			id := k[len(fileType):]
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
func (fdb *DB) IterateFiles(batchHandler func([]models.FileInfo) error) error {
	return fdb.db.View(func(tx *bolt.Tx) error {
		filesBucket := tx.Bucket([]byte("Files"))
		cursor := filesBucket.Cursor()

		batch := make([]models.FileInfo, 0, fdb.batchSize) // 预分配批次容量
		for k, v := cursor.First(); k != nil; k, v = cursor.Next() {
			var file models.FileInfo
			if err := msgpack.Unmarshal(v, &file); err != nil {
				return err
			}
			batch = append(batch, file)

			if len(batch) >= fdb.batchSize {
				if err := batchHandler(batch); err != nil {
					return err
				}
				batch = make([]models.FileInfo, 0, fdb.batchSize) // 重置批次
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

// DeleteFileInfos 批量删除文件信息
func (fdb *DB) DeleteFileInfos(ids []uint32) error {
	// 去重 ID 列表
	idSet := make(map[uint32]struct{}, len(ids))
	for _, id := range ids {
		idSet[id] = struct{}{}
	}

	return fdb.db.Update(func(tx *bolt.Tx) error {
		filesBucket := tx.Bucket([]byte("Files"))
		buckets := map[string]*bolt.Bucket{
			"HashIndex":     tx.Bucket([]byte("HashIndex")),
			"TypeIndex":     tx.Bucket([]byte("TypeIndex")),
			"IsDeleteIndex": tx.Bucket([]byte("IsDeleteIndex")),
			"IconIndex":     tx.Bucket([]byte("IconIndex")),
			"SizeIndex":     tx.Bucket([]byte("SizeIndex")),
			"PathIndex":     tx.Bucket([]byte("PathIndex")),
		}

		for id := range idSet {
			// 获取文件信息以便清理索引
			bKey := utils.Uint32ToBytes(id)
			data := filesBucket.Get(bKey)
			if data == nil {
				continue // 文件不存在，跳过
			}

			var file models.FileInfo
			if err := msgpack.Unmarshal(data, &file); err != nil {
				return fmt.Errorf("failed to decode file info for id %s: %w", id, err)
			}

			// 删除主文件记录
			if err := filesBucket.Delete(bKey); err != nil {
				return fmt.Errorf("failed to delete file info for id %s: %w", id, err)
			}

			// 清理索引
			// HashIndex
			if err := fdb.deleteFromIndex(buckets["HashIndex"], utils.Uint64ToBytes(file.Hash), id); err != nil {
				return fmt.Errorf("failed to delete from HashIndex for id %s: %w", id, err)
			}

			// TypeIndex
			if err := fdb.deleteFromIndex(buckets["TypeIndex"], []byte(file.Type), id); err != nil {
				return fmt.Errorf("failed to delete from TypeIndex for id %s: %w", id, err)
			}

			// IsDeleteIndex
			isDeleteKey := []byte{0}
			if file.IsDelete {
				isDeleteKey = []byte{1}
			}
			if err := fdb.deleteFromIndex(buckets["IsDeleteIndex"], isDeleteKey, id); err != nil {
				return fmt.Errorf("failed to delete from IsDeleteIndex for id %s: %w", id, err)
			}

			// IconIndex
			iconBytes := make([]byte, 8)
			binary.BigEndian.PutUint64(iconBytes, file.Icon)
			if err := fdb.deleteFromIndex(buckets["IconIndex"], iconBytes, id); err != nil {
				return fmt.Errorf("failed to delete from IconIndex for id %s: %w", id, err)
			}

			// SizeIndex
			sizeGroup := getSizeGroup(file.Size)
			if err := fdb.deleteFromIndex(buckets["SizeIndex"], []byte(sizeGroup), id); err != nil {
				return fmt.Errorf("failed to delete from SizeIndex for id %s: %w", id, err)
			}

			// PathIndex
			if err := fdb.deleteFromIndex(buckets["PathIndex"], []byte(file.Path), id); err != nil {
				return fmt.Errorf("failed to delete from PathIndex for id %s: %w", id, err)
			}
		}

		return nil
	})
}

// RestoreFileByIDs 恢复文件，将指定 ID 的文件标记为未删除（IsDelete = false）
func (fdb *DB) RestoreFileByIDs(ids []uint32) error {
	// 去重 ID 列表
	idSet := make(map[uint32]struct{}, len(ids))
	for _, id := range ids {
		idSet[id] = struct{}{}
	}

	return fdb.db.Update(func(tx *bolt.Tx) error {
		filesBucket := tx.Bucket([]byte("Files"))
		isDeleteBucket := tx.Bucket([]byte("IsDeleteIndex"))

		for id := range idSet {
			// 获取文件信息
			bKey := utils.Uint32ToBytes(id)
			data := filesBucket.Get(bKey)
			if data == nil {
				continue // 文件不存在，跳过
			}

			// 解码文件信息
			var file models.FileInfo
			if err := msgpack.Unmarshal(data, &file); err != nil {
				return fmt.Errorf("failed to decode file info for id %s: %w", id, err)
			}

			// 如果已经是未删除状态，跳过
			if !file.IsDelete {
				continue
			}

			// 更新 IsDelete 状态
			file.IsDelete = false

			// 重新编码文件信息
			data, err := msgpack.Marshal(&file)
			if err != nil {
				return fmt.Errorf("failed to encode file info for id %s: %w", id, err)
			}

			// 更新主文件记录
			if err := filesBucket.Put(bKey, data); err != nil {
				return fmt.Errorf("failed to update file info for id %s: %w", id, err)
			}

			// 更新 IsDeleteIndex：从删除索引移除，添加到未删除索引
			if err := fdb.deleteFromIndex(isDeleteBucket, []byte{1}, id); err != nil {
				return fmt.Errorf("failed to delete from IsDeleteIndex for id %s: %w", id, err)
			}
			if err := fdb.updateIndex(tx, "IsDeleteIndex", []byte{0}, id); err != nil {
				return fmt.Errorf("failed to update IsDeleteIndex for id %s: %w", id, err)
			}
		}
		return nil
	})
}

// DeleteFileByIDs 标记文件为已删除（IsDelete = true）
func (fdb *DB) DeleteFileByIDs(ids []uint32) error {
	// 去重 ID 列表
	idSet := make(map[uint32]struct{}, len(ids))
	for _, id := range ids {
		idSet[id] = struct{}{}
	}

	return fdb.db.Update(func(tx *bolt.Tx) error {
		filesBucket := tx.Bucket([]byte("Files"))
		isDeleteBucket := tx.Bucket([]byte("IsDeleteIndex"))

		for id := range idSet {
			// 获取文件信息
			bKey := utils.Uint32ToBytes(id)
			data := filesBucket.Get(bKey)
			if data == nil {
				continue // 文件不存在，跳过
			}

			// 解码文件信息
			var file models.FileInfo
			if err := msgpack.Unmarshal(data, &file); err != nil {
				return fmt.Errorf("failed to decode file info for id %s: %w", id, err)
			}

			// 如果已经是删除状态，跳过
			if file.IsDelete {
				continue
			}

			// 更新 IsDelete 状态
			file.IsDelete = true

			// 重新编码文件信息
			data, err := msgpack.Marshal(&file)
			if err != nil {
				return fmt.Errorf("failed to encode file info for id %s: %w", id, err)
			}

			// 更新主文件记录
			if err := filesBucket.Put(bKey, data); err != nil {
				return fmt.Errorf("failed to update file info for id %s: %w", id, err)
			}

			// 更新 IsDeleteIndex：从未删除索引移除，添加到删除索引
			if err := fdb.deleteFromIndex(isDeleteBucket, []byte{0}, id); err != nil {
				return fmt.Errorf("failed to delete from IsDeleteIndex for id %s: %w", id, err)
			}
			if err := fdb.updateIndex(tx, "IsDeleteIndex", []byte{1}, id); err != nil {
				return fmt.Errorf("failed to update IsDeleteIndex for id %s: %w", id, err)
			}
		}
		return nil
	})
}
