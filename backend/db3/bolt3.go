package db3

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"github.com/cockroachdb/pebble"
	"github.com/corona10/goimagehash"
	"github.com/pkg/errors"
	"github.com/vmihailenco/msgpack/v5"
	"goclean/config"
	"goclean/models"
	"goclean/utils"
	"sort"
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

	if err = msgpack.Unmarshal(data, &systemInfo); err != nil {
		return nil, err
	}
	return &systemInfo, nil
}

// SaveSystemInfo 保存 SystemInfo
func (fdb *DB) SaveSystemInfo(systemInfo *models.SystemInfo) error {
	data, err := msgpack.Marshal(systemInfo)
	if err != nil {
		return err
	}
	key := append(PrefixSystemInfo, []byte(systemInfo.ID)...)
	return fdb.db.Set(key, data, pebble.Sync)
}

// SaveFiles 插入文件并构建所有索引
func (fdb *DB) SaveFiles(files []*models.FileInfo) error {
	batch := fdb.db.NewBatch()
	defer batch.Close()

	for _, f := range files {
		// 1. 主文件记录
		data, err := msgpack.Marshal(f)
		if err != nil {
			return err
		}
		key := append(PrefixFiles, utils.Uint32ToBytes(f.ID)...)
		if err := batch.Set(key, data, nil); err != nil {
			return err
		}

		// 2. HashIndex
		hashKey := utils.Uint64ToBytes(f.Hash)
		if err := fdb.addIndex(batch, PrefixHashIndex, hashKey, f.ID); err != nil {
			return err
		}

		// 3. TypeIndex
		typeKey := []byte(f.Type)
		if err := fdb.addIndex(batch, PrefixTypeIndex, typeKey, f.ID); err != nil {
			return err
		}

		// 4. DeleteIndex
		deleteKey := []byte{0}
		if f.IsDelete {
			deleteKey[0] = 1
		}
		if err := fdb.addIndex(batch, PrefixDeleteIndex, deleteKey, f.ID); err != nil {
			return err
		}

		// 5. IconIndex
		if f.Icon != 0 {
			iconKey := make([]byte, 8)
			binary.BigEndian.PutUint64(iconKey, f.Icon)
			if err := fdb.addIndex(batch, PrefixIconIndex, iconKey, f.ID); err != nil {
				return err
			}
		}

		// 6. SizeIndex
		sizeGroup := []byte(getSizeGroup(f.Size))
		if err := fdb.addIndex(batch, PrefixSizeIndex, sizeGroup, f.ID); err != nil {
			return err
		}

		// 7. PathIndex
		pathKey := []byte(f.Path)
		if err := fdb.addIndex(batch, PrefixPathIndex, pathKey, f.ID); err != nil {
			return err
		}
	}

	return batch.Commit(pebble.NoSync)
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

// FindSameFilesByHash 按 Hash 查找重复文件
func (fdb *DB) FindSameFilesByHash() (map[string][]models.FileInfo, error) {
	// 结果映射，键为哈希文本表示，值为具有相同哈希的文件列表
	result := make(map[string][]models.FileInfo)

	// 临时存储，记录每个哈希值对应的文件ID列表
	hashToIDs := make(map[uint64][]uint32)

	// 迭代哈希索引
	iter, err := fdb.db.NewIter(&pebble.IterOptions{
		LowerBound: PrefixHashIndex,
		UpperBound: append(PrefixHashIndex, 0xff),
	})
	if err != nil {
		return nil, err
	}
	defer iter.Close()

	// 第一步：收集每个哈希值对应的所有文件ID
	for iter.First(); iter.Valid(); iter.Next() {
		key := iter.Key()
		// 检查键的格式是否正确
		if !bytes.HasPrefix(key, PrefixHashIndex) || len(key) != len(PrefixHashIndex)+HashLength+IDLength {
			continue
		}

		// 从键中提取哈希值和文件ID
		hashPart := key[len(PrefixHashIndex) : len(PrefixHashIndex)+HashLength]
		idBytes := key[len(PrefixHashIndex)+HashLength:]

		hash := binary.BigEndian.Uint64(hashPart)
		id := binary.BigEndian.Uint32(idBytes)

		// 将文件ID添加到对应哈希的列表中
		hashToIDs[hash] = append(hashToIDs[hash], id)
	}

	// 第二步：只处理至少有两个文件（即重复）的哈希值
	for hash, ids := range hashToIDs {
		if len(ids) < 2 {
			continue // 跳过只有一个文件的哈希值（非重复）
		}

		// 获取这些文件的完整信息
		files, err := fdb.getFilesByIDs(ids)
		if err != nil {
			return nil, err
		}

		// 跳过获取失败或只有一个文件的情况
		if len(files) < 2 {
			continue
		}

		// 根据文件路径排序，使结果更一致和可读
		sort.Slice(files, func(i, j int) bool {
			return files[i].Path < files[j].Path
		})

		// 将哈希值转换为字符串作为键（以16进制表示）
		hashKey := fmt.Sprintf("%016x", hash)
		result[hashKey] = files
	}

	return result, nil
}

// getFilesByIDs 批量获取文件信息
func (fdb *DB) getFilesByIDs(ids []uint32) ([]models.FileInfo, error) {
	var files []models.FileInfo
	for _, id := range ids {
		file, err := fdb.getFileByID(utils.Uint32ToBytes(id))
		if err != nil {
			continue
		}
		files = append(files, *file)
	}
	return files, nil
}

// FindSimilarFilesByIcon 按 Icon 查找相似文件
func (fdb *DB) FindSimilarFilesByIcon() ([][]models.FileInfo, error) {
	// 步骤1：收集所有非零图标哈希及其对应的文件ID
	iconMap := make(map[uint64][]uint32)
	iter, err := fdb.db.NewIter(&pebble.IterOptions{
		LowerBound: PrefixIconIndex,
		UpperBound: append(PrefixIconIndex, 0xff),
	})
	if err != nil {
		return nil, err
	}
	defer iter.Close()

	for iter.First(); iter.Valid(); iter.Next() {
		key := iter.Key()
		// 检查键的格式是否正确
		if !bytes.HasPrefix(key, PrefixIconIndex) || len(key) != len(PrefixIconIndex)+IconHashLength+IDLength {
			continue
		}

		// 从键中提取图标哈希值和文件ID
		iconHashPart := key[len(PrefixIconIndex) : len(PrefixIconIndex)+IconHashLength]
		idBytes := key[len(PrefixIconIndex)+IconHashLength:]

		iconHash := binary.BigEndian.Uint64(iconHashPart)
		id := binary.BigEndian.Uint32(idBytes)

		// 跳过零值图标哈希
		if iconHash == 0 {
			continue
		}

		// 将文件ID添加到对应哈希的列表中
		iconMap[iconHash] = append(iconMap[iconHash], id)
	}

	// 无有效图标时直接返回
	if len(iconMap) == 0 {
		return nil, nil
	}

	// 步骤2：提取哈希列表用于比较
	hashes := make([]uint64, 0, len(iconMap))
	for h := range iconMap {
		hashes = append(hashes, h)
	}

	// 步骤3：构建相似性图
	// 使用邻接表表示图，连接点是相似的哈希值
	similarityGraph := make(map[uint64][]uint64)

	// 初始化图
	for _, h := range hashes {
		similarityGraph[h] = []uint64{}
	}

	// 构建相似性边
	for i := 0; i < len(hashes)-1; i++ {
		hash1 := hashes[i]
		for j := i + 1; j < len(hashes); j++ {
			hash2 := hashes[j]
			// 如果两个哈希相似，添加边
			if CompareImageIcons(hash1, hash2) {
				similarityGraph[hash1] = append(similarityGraph[hash1], hash2)
				similarityGraph[hash2] = append(similarityGraph[hash2], hash1)
			}
		}
	}

	// 步骤4：使用BFS寻找连通分量，确保组内任意两点的最大距离不超过阈值
	var result [][]models.FileInfo
	visited := make(map[uint64]bool)

	for _, startHash := range hashes {
		if visited[startHash] {
			continue
		}

		// 在这个组中的哈希
		clusterHashes := []uint64{startHash}
		visited[startHash] = true

		// 验证当前组内所有哈希两两之间是否都满足相似性要求
		for i := 0; i < len(clusterHashes); i++ {
			currentHash := clusterHashes[i]

			// 检查其所有相似邻居
			for _, neighborHash := range similarityGraph[currentHash] {
				if visited[neighborHash] {
					continue
				}

				// 验证邻居哈希与组内所有现有哈希的相似性
				allSimilar := true
				for _, existingHash := range clusterHashes {
					// 跳过自身比较
					if existingHash == neighborHash {
						continue
					}

					// 如果邻居与组内任何一个哈希不相似，则不添加
					if !CompareImageIcons(neighborHash, existingHash) {
						allSimilar = false
						break
					}
				}

				// 仅当与组内所有哈希都相似时，才添加到组
				if allSimilar {
					clusterHashes = append(clusterHashes, neighborHash)
					visited[neighborHash] = true
				}
			}
		}

		// 如果组内哈希多于1个，处理这个组
		if len(clusterHashes) > 1 {
			// 收集这个组的所有文件ID
			var fileIDs []uint32
			seenIDs := make(map[uint32]struct{}) // 去重
			for _, h := range clusterHashes {
				for _, id := range iconMap[h] {
					if _, exists := seenIDs[id]; !exists {
						fileIDs = append(fileIDs, id)
						seenIDs[id] = struct{}{}
					}
				}
			}

			// 加载文件信息
			files, err := fdb.getFilesByIDs(fileIDs)
			if err != nil {
				return nil, err
			}

			// 如果有足够的文件，添加到结果中
			if len(files) >= 2 {
				result = append(result, files)
			}
		}
	}

	return result, nil
}

// getPairKey 生成一个唯一键表示一对文件ID
func getPairKey(id1, id2 uint32) uint64 {
	// 确保id1 <= id2，以便相同的对始终有相同的键
	if id1 > id2 {
		id1, id2 = id2, id1
	}
	return (uint64(id1) << 32) | uint64(id2)
}

// CompareImageIcons 比较图像哈希
func CompareImageIcons(hash1, hash2 uint64) bool {
	hashObj1 := goimagehash.NewImageHash(hash1, goimagehash.PHash)
	hashObj2 := goimagehash.NewImageHash(hash2, goimagehash.PHash)
	distance, _ := hashObj1.Distance(hashObj2)
	return distance <= SimThreshold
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

		if err := fdb.delIndex(batch, PrefixHashIndex, utils.Uint64ToBytes(file.Hash), id); err != nil {
			return err
		}
		if err := fdb.delIndex(batch, PrefixTypeIndex, []byte(file.Type), id); err != nil {
			return err
		}
		isDeleteKey := []byte{0}
		if file.IsDelete {
			isDeleteKey = []byte{1}
		}
		if err := fdb.delIndex(batch, PrefixDeleteIndex, isDeleteKey, id); err != nil {
			return err
		}
		iconBytes := make([]byte, 8)
		binary.BigEndian.PutUint64(iconBytes, file.Icon)
		if err := fdb.delIndex(batch, PrefixIconIndex, iconBytes, id); err != nil {
			return err
		}
		sizeGroup := getSizeGroup(file.Size)
		if err := fdb.delIndex(batch, PrefixSizeIndex, []byte(sizeGroup), id); err != nil {
			return err
		}
		if err := fdb.delIndex(batch, PrefixPathIndex, []byte(file.Path), id); err != nil {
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

		if err = batch.Set(bKey, data, nil); err != nil {
			return err
		}

		if err = fdb.delIndex(batch, PrefixDeleteIndex, []byte{1}, id); err != nil {
			return err
		}
		if err = fdb.addIndex(batch, PrefixDeleteIndex, []byte{0}, id); err != nil {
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

		if err := fdb.delIndex(batch, PrefixDeleteIndex, []byte{0}, id); err != nil {
			return err
		}
		if err := fdb.addIndex(batch, PrefixDeleteIndex, []byte{1}, id); err != nil {
			return err
		}
	}
	return batch.Commit(pebble.NoSync)
}

// UpdateFilePreview updates the preview data for a file in the database
func (fdb *DB) UpdateFilePreview(fileId uint32, preview *models.Preview) error {
	// Retrieve the existing file record
	bKey := append(PrefixFiles, utils.Uint32ToBytes(fileId)...)
	data, closer, err := fdb.db.Get(bKey)
	if err == pebble.ErrNotFound {
		return ErrFileNotFound
	}
	if err != nil {
		return err
	}
	defer closer.Close()

	// Unmarshal the existing file data
	var file models.FileInfo
	if err := msgpack.Unmarshal(data, &file); err != nil {
		return err
	}

	// Update the preview field
	file.Preview = *preview

	// Marshal the updated file data
	updatedData, err := msgpack.Marshal(&file)
	if err != nil {
		return err
	}

	// Write the updated file data back to the database
	return fdb.db.Set(bKey, updatedData, pebble.NoSync)
}

// addIndex 更新索引
func (fdb *DB) addIndex(batch *pebble.Batch, prefix, keyPart []byte, id uint32) error {
	return batch.Set(buildKey(prefix, keyPart, id), nil, nil)
}

// delIndex 从索引中删除
func (fdb *DB) delIndex(batch *pebble.Batch, prefix, keyPart []byte, id uint32) error {
	return batch.Delete(buildKey(prefix, keyPart, id), nil)
}

// Close 关闭数据库
func (fdb *DB) Close() error {
	return fdb.db.Close()
}

func buildKey(prefix, keyPart []byte, id uint32) []byte {
	idBytes := utils.Uint32ToBytes(id)
	compositeKey := make([]byte, len(prefix)+len(keyPart)+len(idBytes))
	copy(compositeKey[:len(prefix)], prefix)
	copy(compositeKey[len(prefix):len(prefix)+len(keyPart)], keyPart)
	copy(compositeKey[len(prefix)+len(keyPart):], idBytes)
	return compositeKey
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
