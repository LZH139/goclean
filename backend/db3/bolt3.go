package db3

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"github.com/cockroachdb/pebble"
	"github.com/corona10/goimagehash"
	"github.com/pkg/errors"
	"github.com/vmihailenco/msgpack/v5"
	"goclean/config"
	"goclean/models"
	"goclean/utils"
	"runtime"
	"sync"
	"sync/atomic"
)

// 常量定义
const (
	MB             = 1024 * 1024
	GB             = 1024 * MB
	TB             = 1024 * GB
	BatchSize      = 1000 // 优化为较小的批次，适合嵌入式
	SimThreshold   = 10   // 图像相似性阈值
	IDLength       = 4    // 假设 ID 为 uint32，固定长度
	HashLength     = 8
	IconHashLength = 8
)

// 索引前缀定义
var (
	PrefixFiles       = []byte("F:")  // 主文件数据
	PrefixHashIndex   = []byte("H:")  // 哈希索引
	PrefixIconIndex   = []byte("I:")  // 图标哈希索引
	PrefixSizeIndex   = []byte("S:")  // 文件大小索引
	PrefixTypeIndex   = []byte("T:")  // 文件类型索引
	PrefixDeleteIndex = []byte("D:")  // 删除状态索引
	PrefixPathIndex   = []byte("P:")  // 路径索引
	PrefixSystemInfo  = []byte("SS:") // 系统信息

	MaxWorkers = runtime.NumCPU() / 2 // 限制并发线程数

	ErrFileNotFound       = errors.New("file not found")
	ErrSystemInfoNotFound = errors.New("system info not found")
	ErrPathNotFound       = errors.New("file path not found")
)

// DB 数据库管理结构
type DB struct {
	db        *pebble.DB
	batchSize int
}

// NewFileDB 初始化数据库
func NewFileDB(path string) (*DB, error) {
	// 配置 Pebble 数据库，优化内存使用
	opts := &pebble.Options{
		Cache:           pebble.NewCache(1 * MB), // 1MB 缓存
		MaxOpenFiles:    100,                     // 限制打开文件数
		BytesPerSync:    128 * 1024,              // 每 128KB 同步一次
		MemTableSize:    2 * MB,                  // 内存表大小 2MB
		WALBytesPerSync: 128 * 1024,              // WAL 每 128KB 同步
	}
	db, err := pebble.Open(path, opts)
	if err != nil {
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
	key := append(PrefixSystemInfo, []byte(config.SystemInfoId)...)
	data, closer, err := fdb.db.Get(key)
	if err == pebble.ErrNotFound {
		return nil, ErrSystemInfoNotFound
	}
	if err != nil {
		return nil, err
	}
	defer closer.Close()

	if err := json.Unmarshal(data, &systemInfo); err != nil {
		return nil, err
	}
	return &systemInfo, nil
}

// SaveSystemInfo 保存 SystemInfo
func (fdb *DB) SaveSystemInfo(systemInfo *models.SystemInfo) error {
	data, err := json.Marshal(systemInfo)
	if err != nil {
		return err
	}
	key := append(PrefixSystemInfo, []byte(systemInfo.ID)...)
	return fdb.db.Set(key, data, pebble.Sync) // 同步写入确保一致性
}

// Close 关闭数据库
func (fdb *DB) Close() error {
	return fdb.db.Close()
}

// InsertFiles 仅插入文件信息到主存储，不构建索引
func (fdb *DB) InsertFiles(files []*models.FileInfo) error {
	batch := fdb.db.NewBatch()
	defer batch.Close()

	for _, f := range files {
		data, err := msgpack.Marshal(f)
		if err != nil {
			return err
		}
		key := append(PrefixFiles, utils.Uint32ToBytes(f.ID)...)
		if err := batch.Set(key, data, nil); err != nil {
			return err
		}
	}
	return batch.Commit(pebble.NoSync) // 异步写入提升性能
}

// BuildAllIndexes 为所有文件构建索引
func (fdb *DB) BuildAllIndexes() error {
	return fdb.IterateFiles(func(batch []models.FileInfo) error {
		batchDB := fdb.db.NewBatch()
		defer batchDB.Close()

		for _, f := range batch {
			// HashIndex
			hashKey := utils.Uint64ToBytes(f.Hash)
			if err := fdb.updateIndex(batchDB, PrefixHashIndex, hashKey, f.ID); err != nil {
				return err
			}

			// TypeIndex
			if err := fdb.updateIndex(batchDB, PrefixTypeIndex, []byte(f.Type), f.ID); err != nil {
				return err
			}

			// IsDeleteIndex
			isDeleteKey := []byte{0}
			if f.IsDelete {
				isDeleteKey = []byte{1}
			}
			if err := fdb.updateIndex(batchDB, PrefixDeleteIndex, isDeleteKey, f.ID); err != nil {
				return err
			}

			// IconIndex
			iconBytes := make([]byte, 8)
			binary.BigEndian.PutUint64(iconBytes, f.Icon)
			if err := fdb.updateIndex(batchDB, PrefixIconIndex, iconBytes, f.ID); err != nil {
				return err
			}

			// SizeIndex
			sizeGroup := getSizeGroup(f.Size)
			if err := fdb.updateIndex(batchDB, PrefixSizeIndex, []byte(sizeGroup), f.ID); err != nil {
				return err
			}

			// PathIndex
			if err := fdb.updateIndex(batchDB, PrefixPathIndex, []byte(f.Path), f.ID); err != nil {
				return err
			}
		}
		return batchDB.Commit(pebble.NoSync)
	})
}

// updateIndex 更新索引
func (fdb *DB) updateIndex(batch *pebble.Batch, prefix, keyPart []byte, id uint32) error {
	idBytes := utils.Uint32ToBytes(id)
	compositeKey := make([]byte, len(prefix)+len(keyPart)+IDLength)
	copy(compositeKey[:len(prefix)], prefix)
	copy(compositeKey[len(prefix):len(prefix)+len(keyPart)], keyPart)
	copy(compositeKey[len(prefix)+len(keyPart):], idBytes)
	return batch.Set(compositeKey, nil, nil)
}

// deleteFromIndex 从索引中删除
func (fdb *DB) deleteFromIndex(batch *pebble.Batch, prefix, keyPart []byte, id uint32) error {
	idBytes := utils.Uint32ToBytes(id)
	compositeKey := make([]byte, len(prefix)+len(keyPart)+IDLength)
	copy(compositeKey[:len(prefix)], prefix)
	copy(compositeKey[len(prefix):len(prefix)+len(keyPart)], keyPart)
	copy(compositeKey[len(prefix)+len(keyPart):], idBytes)
	return batch.Delete(compositeKey, nil)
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
	iter, err := fdb.db.NewIter(&pebble.IterOptions{})
	if err != nil {
		return nil, err
	}
	defer iter.Close()

	prefix := append(PrefixPathIndex, []byte(path)...)
	for iter.SeekGE(prefix); iter.Valid() && bytes.HasPrefix(iter.Key(), prefix); iter.Next() {
		if len(iter.Key()) != len(prefix)+IDLength {
			continue
		}
		id := iter.Key()[len(prefix):]
		f, err := fdb.getFileByID(id)
		if err != nil {
			return nil, err
		}
		file = f
		return file, nil
	}
	return nil, ErrPathNotFound
}

// FindDuplicateFilesByHash 按 Hash 查找重复文件
func (fdb *DB) FindDuplicateFilesByHash() (map[string][]models.FileInfo, error) {
	result := make(map[string][]models.FileInfo)
	iter, err := fdb.db.NewIter(&pebble.IterOptions{})
	if err != nil {
		return nil, err
	}
	defer iter.Close()

	var currentHash []byte
	var files []models.FileInfo

	for iter.SeekGE(PrefixHashIndex); iter.Valid() && bytes.HasPrefix(iter.Key(), PrefixHashIndex); iter.Next() {
		key := iter.Key()
		if len(key) != len(PrefixHashIndex)+HashLength+IDLength {
			continue
		}
		hash := key[len(PrefixHashIndex) : len(key)-IDLength]
		id := key[len(key)-IDLength:]

		if currentHash != nil && !bytes.Equal(hash, currentHash) {
			if len(files) > 1 {
				result[string(currentHash)] = files
			}
			files = nil
		}

		file, err := fdb.getFileByID(id)
		if err != nil {
			return nil, err
		}
		files = append(files, *file)
		currentHash = hash
	}

	if currentHash != nil && len(files) > 1 {
		result[string(currentHash)] = files
	}

	return result, nil
}

// FindSimilarFilesByIcon 按 Icon 查找相似文件
func (fdb *DB) FindSimilarFilesByIcon() ([][]models.FileInfo, error) {
	// 收集非零图标哈希
	iconMap := make(map[uint64][][]byte)
	iter, err := fdb.db.NewIter(&pebble.IterOptions{})
	if err != nil {
		return nil, err
	}
	defer iter.Close()

	for iter.SeekGE(PrefixIconIndex); iter.Valid() && bytes.HasPrefix(iter.Key(), PrefixIconIndex); iter.Next() {
		key := iter.Key()
		if len(key) != len(PrefixIconIndex)+IconHashLength+IDLength {
			continue
		}
		iconHash := binary.BigEndian.Uint64(key[len(PrefixIconIndex) : len(PrefixIconIndex)+8])
		if iconHash == 0 {
			continue
		}
		id := key[len(PrefixIconIndex)+IconHashLength:]
		iconMap[iconHash] = append(iconMap[iconHash], id)
	}

	if len(iconMap) == 0 {
		return nil, nil
	}

	hashes := make([]uint64, 0, len(iconMap))
	for h := range iconMap {
		hashes = append(hashes, h)
	}

	// 并查集
	type dsu struct {
		parent map[uint64]uint64
		rank   map[uint64]int
	}

	unionFind := &dsu{
		parent: make(map[uint64]uint64, len(hashes)),
		rank:   make(map[uint64]int, len(hashes)),
	}
	for _, h := range hashes {
		unionFind.parent[h] = h
		unionFind.rank[h] = 1
	}

	var find func(uint64) uint64
	find = func(h uint64) uint64 {
		if unionFind.parent[h] != h {
			unionFind.parent[h] = find(unionFind.parent[h])
		}
		return unionFind.parent[h]
	}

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

	// 并行比较
	pairChan := make(chan [2]uint64, 256) // 减小缓冲区
	var wg sync.WaitGroup
	currentI := int32(-1)

	for i := 0; i < MaxWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := atomic.AddInt32(&currentI, 1)
				if i >= int32(len(hashes)-1) {
					return
				}
				baseHash := hashes[i]
				for j := i + 1; j < int32(len(hashes)); j++ {
					compareHash := hashes[j]
					if CompareImageHashes(baseHash, compareHash, SimThreshold) {
						pairChan <- [2]uint64{baseHash, compareHash}
					}
				}
			}
		}()
	}

	go func() {
		wg.Wait()
		close(pairChan)
	}()

	for pair := range pairChan {
		union(pair[0], pair[1])
	}

	// 构建分组
	groups := make(map[uint64][]uint64)
	for _, h := range hashes {
		root := find(h)
		groups[root] = append(groups[root], h)
	}

	var result [][]models.FileInfo
	for _, members := range groups {
		if len(members) < 2 {
			continue
		}

		var fileIDs [][]byte
		for _, h := range members {
			fileIDs = append(fileIDs, iconMap[h]...)
		}

		var fileGroup []models.FileInfo
		batchSize := 50
		for i := 0; i < len(fileIDs); i += batchSize {
			end := i + batchSize
			if end > len(fileIDs) {
				end = len(fileIDs)
			}

			for _, id := range fileIDs[i:end] {
				file, err := fdb.getFileByID(id)
				if err != nil {
					return nil, err
				}
				fileGroup = append(fileGroup, *file)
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
	return fdb.getFileByID(utils.Uint32ToBytes(id))
}

// getFileByID 获取文件
func (fdb *DB) getFileByID(id []byte) (*models.FileInfo, error) {
	key := append(PrefixFiles, id...)
	data, closer, err := fdb.db.Get(key)
	if err == pebble.ErrNotFound {
		return nil, ErrFileNotFound
	}
	if err != nil {
		return nil, err
	}
	defer closer.Close()

	var file models.FileInfo
	if err := msgpack.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	return &file, nil
}

// FindDeletedFiles 查找被删除的文件
func (fdb *DB) FindDeletedFiles() ([]models.FileInfo, error) {
	var files []models.FileInfo
	iter, err := fdb.db.NewIter(&pebble.IterOptions{})
	if err != nil {
		return nil, err
	}
	defer iter.Close()

	prefix := append(PrefixDeleteIndex, []byte{1}...)
	for iter.SeekGE(prefix); iter.Valid() && bytes.HasPrefix(iter.Key(), prefix); iter.Next() {
		if len(iter.Key()) != len(prefix)+IDLength {
			continue
		}
		file, err := fdb.getFileByID(iter.Key()[len(prefix):])
		if err != nil {
			return nil, err
		}
		files = append(files, *file)
	}
	return files, nil
}

// FindLargeFilesBySize 按大小分组查找大文件
func (fdb *DB) FindLargeFilesBySize() (map[string][]models.FileInfo, error) {
	result := make(map[string][]models.FileInfo)
	groups := []string{">1TB", ">500GB", ">100GB", ">10GB", ">1GB", ">500MB", ">100MB", ">50MB"}

	iter, err := fdb.db.NewIter(&pebble.IterOptions{})
	if err != nil {
		return nil, err
	}
	defer iter.Close()

	for _, group := range groups {
		var files []models.FileInfo
		prefix := append(PrefixSizeIndex, []byte(group)...)
		for iter.SeekGE(prefix); iter.Valid() && bytes.HasPrefix(iter.Key(), prefix); iter.Next() {
			if len(iter.Key()) != len(prefix)+IDLength {
				continue
			}
			file, err := fdb.getFileByID(iter.Key()[len(prefix):])
			if err != nil {
				return nil, err
			}
			files = append(files, *file)
		}
		if len(files) > 0 {
			result[group] = files
		}
	}
	return result, nil
}

// FindFilesByType 按类型查找文件
func (fdb *DB) FindFilesByType(fileType string) ([]models.FileInfo, error) {
	var files []models.FileInfo
	iter, err := fdb.db.NewIter(&pebble.IterOptions{})
	if err != nil {
		return nil, err
	}
	defer iter.Close()

	prefix := append(PrefixTypeIndex, []byte(fileType)...)
	for iter.SeekGE(prefix); iter.Valid() && bytes.HasPrefix(iter.Key(), prefix); iter.Next() {
		if len(iter.Key()) != len(prefix)+IDLength {
			continue
		}
		file, err := fdb.getFileByID(iter.Key()[len(prefix):])
		if err != nil {
			return nil, err
		}
		files = append(files, *file)
	}
	return files, nil
}

// IterateFiles 分批遍历所有文件
func (fdb *DB) IterateFiles(batchHandler func([]models.FileInfo) error) error {
	iter, err := fdb.db.NewIter(&pebble.IterOptions{})
	if err != nil {
		return err
	}
	defer iter.Close()

	batch := make([]models.FileInfo, 0, fdb.batchSize)
	for iter.SeekGE(PrefixFiles); iter.Valid() && bytes.HasPrefix(iter.Key(), PrefixFiles); iter.Next() {
		var file models.FileInfo
		if err := msgpack.Unmarshal(iter.Value(), &file); err != nil {
			return err
		}
		batch = append(batch, file)

		if len(batch) >= fdb.batchSize {
			if err := batchHandler(batch); err != nil {
				return err
			}
			batch = make([]models.FileInfo, 0, fdb.batchSize)
		}
	}

	if len(batch) > 0 {
		if err := batchHandler(batch); err != nil {
			return err
		}
	}
	return nil
}

// DeleteFileInfos 批量删除文件信息
func (fdb *DB) DeleteFileInfos(ids []uint32) error {
	idSet := make(map[uint32]struct{}, len(ids))
	for _, id := range ids {
		idSet[id] = struct{}{}
	}

	batch := fdb.db.NewBatch()
	defer batch.Close()

	for id := range idSet {
		bKey := append(PrefixFiles, utils.Uint32ToBytes(id)...)
		data, closer, err := fdb.db.Get(bKey)
		if err == pebble.ErrNotFound {
			continue
		}
		if err != nil {
			return err
		}
		defer closer.Close()

		var file models.FileInfo
		if err := msgpack.Unmarshal(data, &file); err != nil {
			return err
		}

		if err := batch.Delete(bKey, nil); err != nil {
			return err
		}

		if err := fdb.deleteFromIndex(batch, PrefixHashIndex, utils.Uint64ToBytes(file.Hash), id); err != nil {
			return err
		}
		if err := fdb.deleteFromIndex(batch, PrefixTypeIndex, []byte(file.Type), id); err != nil {
			return err
		}
		isDeleteKey := []byte{0}
		if file.IsDelete {
			isDeleteKey = []byte{1}
		}
		if err := fdb.deleteFromIndex(batch, PrefixDeleteIndex, isDeleteKey, id); err != nil {
			return err
		}
		iconBytes := make([]byte, 8)
		binary.BigEndian.PutUint64(iconBytes, file.Icon)
		if err := fdb.deleteFromIndex(batch, PrefixIconIndex, iconBytes, id); err != nil {
			return err
		}
		sizeGroup := getSizeGroup(file.Size)
		if err := fdb.deleteFromIndex(batch, PrefixSizeIndex, []byte(sizeGroup), id); err != nil {
			return err
		}
		if err := fdb.deleteFromIndex(batch, PrefixPathIndex, []byte(file.Path), id); err != nil {
			return err
		}
	}

	return batch.Commit(pebble.NoSync)
}

// RestoreFileByIDs 恢复文件
func (fdb *DB) RestoreFileByIDs(ids []uint32) error {
	idSet := make(map[uint32]struct{}, len(ids))
	for _, id := range ids {
		idSet[id] = struct{}{}
	}

	batch := fdb.db.NewBatch()
	defer batch.Close()

	for id := range idSet {
		bKey := append(PrefixFiles, utils.Uint32ToBytes(id)...)
		data, closer, err := fdb.db.Get(bKey)
		if err == pebble.ErrNotFound {
			continue
		}
		if err != nil {
			return err
		}
		defer closer.Close()

		var file models.FileInfo
		if err := msgpack.Unmarshal(data, &file); err != nil {
			return err
		}

		if !file.IsDelete {
			continue
		}

		file.IsDelete = false
		data, err = msgpack.Marshal(&file)
		if err != nil {
			return err
		}

		if err := batch.Set(bKey, data, nil); err != nil {
			return err
		}

		if err := fdb.deleteFromIndex(batch, PrefixDeleteIndex, []byte{1}, id); err != nil {
			return err
		}
		if err := fdb.updateIndex(batch, PrefixDeleteIndex, []byte{0}, id); err != nil {
			return err
		}
	}
	return batch.Commit(pebble.NoSync)
}

// DeleteFileByIDs 标记文件为已删除
func (fdb *DB) DeleteFileByIDs(ids []uint32) error {
	idSet := make(map[uint32]struct{}, len(ids))
	for _, id := range ids {
		idSet[id] = struct{}{}
	}

	batch := fdb.db.NewBatch()
	defer batch.Close()

	for id := range idSet {
		bKey := append(PrefixFiles, utils.Uint32ToBytes(id)...)
		data, closer, err := fdb.db.Get(bKey)
		if err == pebble.ErrNotFound {
			continue
		}
		if err != nil {
			return err
		}
		defer closer.Close()

		var file models.FileInfo
		if err := msgpack.Unmarshal(data, &file); err != nil {
			return err
		}

		if file.IsDelete {
			continue
		}

		file.IsDelete = true
		data, err = msgpack.Marshal(&file)
		if err != nil {
			return err
		}

		if err := batch.Set(bKey, data, nil); err != nil {
			return err
		}

		if err := fdb.deleteFromIndex(batch, PrefixDeleteIndex, []byte{0}, id); err != nil {
			return err
		}
		if err := fdb.updateIndex(batch, PrefixDeleteIndex, []byte{1}, id); err != nil {
			return err
		}
	}
	return batch.Commit(pebble.NoSync)
}
