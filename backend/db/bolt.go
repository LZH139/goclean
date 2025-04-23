package db

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/rs/zerolog"
	"go.etcd.io/bbolt"
	"goclean/config"
	"goclean/log"
	"goclean/models"
)

// BoltDB 封装 bbolt 数据库
type BoltDB struct {
	db     *bbolt.DB
	logger zerolog.Logger
}

// buckets 定义
var (
	bucketSystemInfo    = []byte("system_info")
	bucketFileInfo      = []byte("file_info")
	bucketIndexIsDelete = []byte("index_is_delete")
	bucketIndexType     = []byte("index_type")
	bucketIndexHash     = []byte("index_hash")
	bucketIndexSize     = []byte("index_size")
	bucketIndexPreview  = []byte("index_preview")
)

// Query 模拟 Storm 的查询条件
type Query struct {
	IsDelete *bool
	Type     *string
	Types    []string
	Hash     *string
	MinSize  *int64
	IDs      []string
	Limit    int
	Skip     int
	Preview  *string
}

// NewBoltDB 初始化 bbolt 数据库
func NewBoltDB(dbPath string) (*BoltDB, error) {
	// 确保数据库目录存在
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, fmt.Errorf("failed to create db directory: %v", err)
	}

	// 打开 bbolt 数据库
	db, err := bbolt.Open(dbPath, 0600, &bbolt.Options{Timeout: 1 * time.Second})
	if err != nil {
		return nil, fmt.Errorf("failed to open bbolt database: %v", err)
	}

	// 初始化 buckets
	err = db.Update(func(tx *bbolt.Tx) error {
		for _, bucket := range [][]byte{
			bucketSystemInfo,
			bucketFileInfo,
			bucketIndexIsDelete,
			bucketIndexType,
			bucketIndexHash,
			bucketIndexSize,
			bucketIndexPreview,
		} {
			if _, err := tx.CreateBucketIfNotExists(bucket); err != nil {
				return fmt.Errorf("failed to create bucket %s: %v", string(bucket), err)
			}
		}
		return nil
	})
	if err != nil {
		db.Close()
		return nil, err
	}

	return &BoltDB{
		db:     db,
		logger: log.Logger,
	}, nil
}

// Close 关闭数据库
func (b *BoltDB) Close() error {
	return b.db.Close()
}

// GetSystemInfo 获取 SystemInfo
func (b *BoltDB) GetSystemInfo() (*models.SystemInfo, error) {
	var systemInfo models.SystemInfo
	err := b.db.View(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket(bucketSystemInfo)
		data := bucket.Get([]byte(config.SystemInfoId))
		if data == nil {
			return fmt.Errorf("system info not found")
		}
		return json.Unmarshal(data, &systemInfo)
	})
	if err != nil {
		b.logger.Error().Err(err).Msg("Failed to get system info")
		return nil, err
	}
	return &systemInfo, nil
}

// SaveSystemInfo 保存 SystemInfo
func (b *BoltDB) SaveSystemInfo(systemInfo *models.SystemInfo) error {
	data, err := json.Marshal(systemInfo)
	if err != nil {
		b.logger.Error().Err(err).Msg("Failed to marshal system info")
		return err
	}

	err = b.db.Update(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket(bucketSystemInfo)
		return bucket.Put([]byte(systemInfo.ID), data)
	})
	if err != nil {
		b.logger.Error().Err(err).Msg("Failed to save system info")
		return err
	}
	b.logger.Debug().Msg("Saved system info")
	return nil
}

// GetFileInfo 按 ID 获取 FileInfo
func (b *BoltDB) GetFileInfo(id string) (*models.FileInfo, error) {
	var fileInfo models.FileInfo
	err := b.db.View(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket(bucketFileInfo)
		data := bucket.Get([]byte(id))
		if data == nil {
			return fmt.Errorf("file info not found: %s", id)
		}
		return json.Unmarshal(data, &fileInfo)
	})
	if err != nil {
		b.logger.Error().Err(err).Str("id", id).Msg("Failed to get file info")
		return nil, err
	}
	return &fileInfo, nil
}

// SaveFileInfos 批量保存 FileInfo，并更新索引
func (b *BoltDB) SaveFileInfos(fileInfos []*models.FileInfo) error {
	err := b.db.Update(func(tx *bbolt.Tx) error {
		fileBucket := tx.Bucket(bucketFileInfo)
		isDeleteBucket := tx.Bucket(bucketIndexIsDelete)
		typeBucket := tx.Bucket(bucketIndexType)
		hashBucket := tx.Bucket(bucketIndexHash)
		sizeBucket := tx.Bucket(bucketIndexSize)
		previewBucket := tx.Bucket(bucketIndexPreview)

		for _, fi := range fileInfos {
			// 保存 FileInfo
			data, err := json.Marshal(fi)
			if err != nil {
				b.logger.Error().Err(err).Str("id", fi.ID).Msg("Failed to marshal file info")
				continue
			}
			if err := fileBucket.Put([]byte(fi.ID), data); err != nil {
				b.logger.Error().Err(err).Str("id", fi.ID).Msg("Failed to save file info")
				continue
			}

			// 更新 IsDelete 索引
			isDeleteKey := []byte(fmt.Sprintf("%v", fi.IsDelete))
			var ids []string
			if data := isDeleteBucket.Get(isDeleteKey); data != nil {
				if err := json.Unmarshal(data, &ids); err != nil {
					b.logger.Error().Err(err).Msg("Failed to unmarshal is_delete index")
				}
			}
			ids = append(ids, fi.ID)
			if data, err := json.Marshal(ids); err == nil {
				isDeleteBucket.Put(isDeleteKey, data)
			}

			// 更新 Type 索引
			if fi.Type != "" {
				var typeIDs []string
				if data := typeBucket.Get([]byte(fi.Type)); data != nil {
					if err := json.Unmarshal(data, &typeIDs); err != nil {
						b.logger.Error().Err(err).Msg("Failed to unmarshal type index")
					}
				}
				typeIDs = append(typeIDs, fi.ID)
				if data, err := json.Marshal(typeIDs); err == nil {
					typeBucket.Put([]byte(fi.Type), data)
				}
			}

			// 更新 Hash 索引
			if fi.Hash != "" {
				var hashIDs []string
				if data := hashBucket.Get([]byte(fi.Hash)); data != nil {
					if err := json.Unmarshal(data, &hashIDs); err != nil {
						b.logger.Error().Err(err).Msg("Failed to unmarshal hash index")
					}
				}
				hashIDs = append(hashIDs, fi.ID)
				if data, err := json.Marshal(hashIDs); err == nil {
					hashBucket.Put([]byte(fi.Hash), data)
				}
			}

			// 更新 Size 索引
			sizeKey := []byte(fmt.Sprintf("%020d", fi.Size))
			var sizeIDs []string
			if data := sizeBucket.Get(sizeKey); data != nil {
				if err := json.Unmarshal(data, &sizeIDs); err != nil {
					b.logger.Error().Err(err).Msg("Failed to unmarshal size index")
				}
			}
			sizeIDs = append(sizeIDs, fi.ID)
			if data, err := json.Marshal(sizeIDs); err == nil {
				sizeBucket.Put(sizeKey, data)
			}

			// 更新 Preview 索引
			previewKey := []byte(fi.Preview)
			var previewIDs []string
			if data := previewBucket.Get(previewKey); data != nil {
				if err := json.Unmarshal(data, &previewIDs); err != nil {
					b.logger.Error().Err(err).Msg("Failed to unmarshal preview index")
				}
			}
			previewIDs = append(previewIDs, fi.ID)
			if data, err := json.Marshal(previewIDs); err == nil {
				previewBucket.Put(previewKey, data)
			}
		}
		return nil
	})
	if err != nil {
		b.logger.Error().Err(err).Msg("Failed to save file infos")
		return err
	}
	b.logger.Debug().Int("count", len(fileInfos)).Msg("Saved file infos")
	return nil
}

// DeleteFileInfos 按 ID 批量删除 FileInfo，并更新索引
func (b *BoltDB) DeleteFileInfos(ids []string) error {
	err := b.db.Update(func(tx *bbolt.Tx) error {
		fileBucket := tx.Bucket(bucketFileInfo)
		isDeleteBucket := tx.Bucket(bucketIndexIsDelete)
		typeBucket := tx.Bucket(bucketIndexType)
		hashBucket := tx.Bucket(bucketIndexHash)
		sizeBucket := tx.Bucket(bucketIndexSize)
		previewBucket := tx.Bucket(bucketIndexPreview)

		for _, id := range ids {
			// 获取 FileInfo 以更新索引
			var fi models.FileInfo
			if data := fileBucket.Get([]byte(id)); data != nil {
				if err := json.Unmarshal(data, &fi); err != nil {
					b.logger.Error().Err(err).Str("id", id).Msg("Failed to unmarshal file info")
					continue
				}
			} else {
				continue
			}

			// 删除 FileInfo
			if err := fileBucket.Delete([]byte(id)); err != nil {
				b.logger.Error().Err(err).Str("id", id).Msg("Failed to delete file info")
			}

			// 更新 IsDelete 索引
			isDeleteKey := []byte(fmt.Sprintf("%v", fi.IsDelete))
			var isDeleteIDs []string
			if data := isDeleteBucket.Get(isDeleteKey); data != nil {
				if err := json.Unmarshal(data, &isDeleteIDs); err == nil {
					isDeleteIDs = removeID(isDeleteIDs, id)
					if len(isDeleteIDs) > 0 {
						if data, err := json.Marshal(isDeleteIDs); err == nil {
							isDeleteBucket.Put(isDeleteKey, data)
						}
					} else {
						isDeleteBucket.Delete(isDeleteKey)
					}
				}
			}

			// 更新 Type 索引
			if fi.Type != "" {
				var typeIDs []string
				if data := typeBucket.Get([]byte(fi.Type)); data != nil {
					if err := json.Unmarshal(data, &typeIDs); err == nil {
						typeIDs = removeID(typeIDs, id)
						if len(typeIDs) > 0 {
							if data, err := json.Marshal(typeIDs); err == nil {
								typeBucket.Put([]byte(fi.Type), data)
							}
						} else {
							typeBucket.Delete([]byte(fi.Type))
						}
					}
				}
			}

			// 更新 Hash 索引
			if fi.Hash != "" {
				var hashIDs []string
				if data := hashBucket.Get([]byte(fi.Hash)); data != nil {
					if err := json.Unmarshal(data, &hashIDs); err == nil {
						hashIDs = removeID(hashIDs, id)
						if len(hashIDs) > 0 {
							if data, err := json.Marshal(hashIDs); err == nil {
								hashBucket.Put([]byte(fi.Hash), data)
							}
						} else {
							hashBucket.Delete([]byte(fi.Hash))
						}
					}
				}
			}

			// 更新 Size 索引
			sizeKey := []byte(fmt.Sprintf("%020d", fi.Size))
			var sizeIDs []string
			if data := sizeBucket.Get(sizeKey); data != nil {
				if err := json.Unmarshal(data, &sizeIDs); err == nil {
					sizeIDs = removeID(sizeIDs, id)
					if len(sizeIDs) > 0 {
						if data, err := json.Marshal(sizeIDs); err == nil {
							sizeBucket.Put(sizeKey, data)
						}
					} else {
						sizeBucket.Delete(sizeKey)
					}
				}
			}

			// 更新 Preview 索引
			previewKey := []byte(fi.Preview)
			var previewIDs []string
			if data := previewBucket.Get(previewKey); data != nil {
				if err := json.Unmarshal(data, &previewIDs); err == nil {
					previewIDs = removeID(previewIDs, id)
					if len(previewIDs) > 0 {
						if data, err := json.Marshal(previewIDs); err == nil {
							previewBucket.Put(previewKey, data)
						}
					} else {
						previewBucket.Delete(previewKey)
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		b.logger.Error().Err(err).Msg("Failed to delete file infos")
		return err
	}
	b.logger.Debug().Int("count", len(ids)).Msg("Deleted file infos")
	return nil
}

// UpdateFileInfoField 更新 FileInfo 的指定字段，并更新索引
func (b *BoltDB) UpdateFileInfoField(id, field string, value interface{}) error {
	err := b.db.Update(func(tx *bbolt.Tx) error {
		fileBucket := tx.Bucket(bucketFileInfo)
		isDeleteBucket := tx.Bucket(bucketIndexIsDelete)
		typeBucket := tx.Bucket(bucketIndexType)
		hashBucket := tx.Bucket(bucketIndexHash)
		sizeBucket := tx.Bucket(bucketIndexSize)
		previewBucket := tx.Bucket(bucketIndexPreview)

		// 获取当前 FileInfo
		var fi models.FileInfo
		data := fileBucket.Get([]byte(id))
		if data == nil {
			return fmt.Errorf("file info not found: %s", id)
		}
		if err := json.Unmarshal(data, &fi); err != nil {
			return err
		}

		// 保存旧值以更新索引
		oldIsDelete := fi.IsDelete
		oldType := fi.Type
		oldHash := fi.Hash
		oldSize := fi.Size
		oldPreview := fi.Preview

		// 更新字段
		switch field {
		case "IsDelete":
			if v, ok := value.(bool); ok {
				fi.IsDelete = v
			} else {
				return fmt.Errorf("invalid value for IsDelete")
			}
		case "Type":
			if v, ok := value.(string); ok {
				fi.Type = v
			} else {
				return fmt.Errorf("invalid value for Type")
			}
		case "Hash":
			if v, ok := value.(string); ok {
				fi.Hash = v
			} else {
				return fmt.Errorf("invalid value for Hash")
			}
		case "Size":
			if v, ok := value.(int64); ok {
				fi.Size = v
			} else {
				return fmt.Errorf("invalid value for Size")
			}
		case "Preview":
			if v, ok := value.(string); ok {
				fi.Preview = v
			} else {
				return fmt.Errorf("invalid value for Preview")
			}
		default:
			return fmt.Errorf("unsupported field: %s", field)
		}

		// 保存更新后的 FileInfo
		data, err := json.Marshal(fi)
		if err != nil {
			return err
		}
		if err := fileBucket.Put([]byte(id), data); err != nil {
			return err
		}

		// 更新 IsDelete 索引
		if field == "IsDelete" {
			oldKey := []byte(fmt.Sprintf("%v", oldIsDelete))
			newKey := []byte(fmt.Sprintf("%v", fi.IsDelete))
			var oldIDs, newIDs []string
			if data := isDeleteBucket.Get(oldKey); data != nil {
				if err := json.Unmarshal(data, &oldIDs); err == nil {
					oldIDs = removeID(oldIDs, id)
					if len(oldIDs) > 0 {
						if data, err := json.Marshal(oldIDs); err == nil {
							isDeleteBucket.Put(oldKey, data)
						}
					} else {
						isDeleteBucket.Delete(oldKey)
					}
				}
			}
			if data := isDeleteBucket.Get(newKey); data != nil {
				if err := json.Unmarshal(data, &newIDs); err == nil {
					newIDs = append(newIDs, id)
					if data, err := json.Marshal(newIDs); err == nil {
						isDeleteBucket.Put(newKey, data)
					}
				}
			} else {
				if data, err := json.Marshal([]string{id}); err == nil {
					isDeleteBucket.Put(newKey, data)
				}
			}
		}

		// 更新 Type 索引
		if field == "Type" && oldType != fi.Type {
			var oldTypeIDs, newTypeIDs []string
			if data := typeBucket.Get([]byte(oldType)); data != nil {
				if err := json.Unmarshal(data, &oldTypeIDs); err == nil {
					oldTypeIDs = removeID(oldTypeIDs, id)
					if len(oldTypeIDs) > 0 {
						if data, err := json.Marshal(oldTypeIDs); err == nil {
							typeBucket.Put([]byte(oldType), data)
						}
					} else {
						typeBucket.Delete([]byte(oldType))
					}
				}
			}
			if data := typeBucket.Get([]byte(fi.Type)); data != nil {
				if err := json.Unmarshal(data, &newTypeIDs); err == nil {
					newTypeIDs = append(newTypeIDs, id)
					if data, err := json.Marshal(newTypeIDs); err == nil {
						typeBucket.Put([]byte(fi.Type), data)
					}
				}
			} else {
				if data, err := json.Marshal([]string{id}); err == nil {
					typeBucket.Put([]byte(fi.Type), data)
				}
			}
		}

		// 更新 Hash 索引
		if field == "Hash" && oldHash != fi.Hash {
			var oldHashIDs, newHashIDs []string
			if data := hashBucket.Get([]byte(oldHash)); data != nil {
				if err := json.Unmarshal(data, &oldHashIDs); err == nil {
					oldHashIDs = removeID(oldHashIDs, id)
					if len(oldHashIDs) > 0 {
						if data, err := json.Marshal(oldHashIDs); err == nil {
							hashBucket.Put([]byte(oldHash), data)
						}
					} else {
						hashBucket.Delete([]byte(oldHash))
					}
				}
			}
			if data := hashBucket.Get([]byte(fi.Hash)); data != nil {
				if err := json.Unmarshal(data, &newHashIDs); err == nil {
					newHashIDs = append(newHashIDs, id)
					if data, err := json.Marshal(newHashIDs); err == nil {
						hashBucket.Put([]byte(fi.Hash), data)
					}
				}
			} else {
				if data, err := json.Marshal([]string{id}); err == nil {
					hashBucket.Put([]byte(fi.Hash), data)
				}
			}
		}

		// 更新 Size 索引
		if field == "Size" && oldSize != fi.Size {
			oldSizeKey := []byte(fmt.Sprintf("%020d", oldSize))
			newSizeKey := []byte(fmt.Sprintf("%020d", fi.Size))
			var oldSizeIDs, newSizeIDs []string
			if data := sizeBucket.Get(oldSizeKey); data != nil {
				if err := json.Unmarshal(data, &oldSizeIDs); err == nil {
					oldSizeIDs = removeID(oldSizeIDs, id)
					if len(oldSizeIDs) > 0 {
						if data, err := json.Marshal(oldSizeIDs); err == nil {
							sizeBucket.Put(oldSizeKey, data)
						}
					} else {
						sizeBucket.Delete(oldSizeKey)
					}
				}
			}
			if data := sizeBucket.Get(newSizeKey); data != nil {
				if err := json.Unmarshal(data, &newSizeIDs); err == nil {
					newSizeIDs = append(newSizeIDs, id)
					if data, err := json.Marshal(newSizeIDs); err == nil {
						sizeBucket.Put(newSizeKey, data)
					}
				}
			} else {
				if data, err := json.Marshal([]string{id}); err == nil {
					sizeBucket.Put(newSizeKey, data)
				}
			}
		}

		// 更新 Preview 索引
		if field == "Preview" && oldPreview != fi.Preview {
			var oldPreviewIDs, newPreviewIDs []string
			if data := previewBucket.Get([]byte(oldPreview)); data != nil {
				if err := json.Unmarshal(data, &oldPreviewIDs); err == nil {
					oldPreviewIDs = removeID(oldPreviewIDs, id)
					if len(oldPreviewIDs) > 0 {
						if data, err := json.Marshal(oldPreviewIDs); err == nil {
							previewBucket.Put([]byte(oldPreview), data)
						}
					} else {
						previewBucket.Delete([]byte(oldPreview))
					}
				}
			}
			if data := previewBucket.Get([]byte(fi.Preview)); data != nil {
				if err := json.Unmarshal(data, &newPreviewIDs); err == nil {
					newPreviewIDs = append(newPreviewIDs, id)
					if data, err := json.Marshal(newPreviewIDs); err == nil {
						previewBucket.Put([]byte(fi.Preview), data)
					}
				}
			} else {
				if data, err := json.Marshal([]string{id}); err == nil {
					previewBucket.Put([]byte(fi.Preview), data)
				}
			}
		}

		return nil
	})
	if err != nil {
		b.logger.Error().Err(err).Str("id", id).Str("field", field).Msg("Failed to update file info field")
		return err
	}
	b.logger.Debug().Str("id", id).Str("field", field).Msg("Updated file info field")
	return nil
}

// FindFilesByQuery 根据查询条件查找 FileInfo
func (b *BoltDB) FindFilesByQuery(query Query) ([]*models.FileInfo, error) {
	var resultIDs []string

	err := b.db.View(func(tx *bbolt.Tx) error {
		isDeleteBucket := tx.Bucket(bucketIndexIsDelete)
		typeBucket := tx.Bucket(bucketIndexType)
		hashBucket := tx.Bucket(bucketIndexHash)
		sizeBucket := tx.Bucket(bucketIndexSize)
		previewBucket := tx.Bucket(bucketIndexPreview)

		// 处理 ID 查询
		if len(query.IDs) > 0 {
			resultIDs = query.IDs
		}

		// 处理 IsDelete 查询
		if query.IsDelete != nil {
			isDeleteKey := []byte(fmt.Sprintf("%v", *query.IsDelete))
			if data := isDeleteBucket.Get(isDeleteKey); data != nil {
				var ids []string
				if err := json.Unmarshal(data, &ids); err != nil {
					return err
				}
				if len(resultIDs) == 0 {
					resultIDs = ids
				} else {
					resultIDs = intersectIDs(resultIDs, ids)
				}
			} else {
				resultIDs = nil
			}
		}

		// 处理 Type 查询
		if query.Type != nil {
			if data := typeBucket.Get([]byte(*query.Type)); data != nil {
				var ids []string
				if err := json.Unmarshal(data, &ids); err != nil {
					return err
				}
				if len(resultIDs) == 0 {
					resultIDs = ids
				} else {
					resultIDs = intersectIDs(resultIDs, ids)
				}
			} else {
				resultIDs = nil
			}
		} else if len(query.Types) > 0 {
			var typeIDs []string
			for _, t := range query.Types {
				if data := typeBucket.Get([]byte(t)); data != nil {
					var ids []string
					if err := json.Unmarshal(data, &ids); err != nil {
						return err
					}
					typeIDs = append(typeIDs, ids...)
				}
			}
			if len(typeIDs) > 0 {
				if len(resultIDs) == 0 {
					resultIDs = typeIDs
				} else {
					resultIDs = intersectIDs(resultIDs, typeIDs)
				}
			} else {
				resultIDs = nil
			}
		}

		// 处理 Hash 查询
		if query.Hash != nil && *query.Hash != "" {
			if data := hashBucket.Get([]byte(*query.Hash)); data != nil {
				var ids []string
				if err := json.Unmarshal(data, &ids); err != nil {
					return err
				}
				if len(resultIDs) == 0 {
					resultIDs = ids
				} else {
					resultIDs = intersectIDs(resultIDs, ids)
				}
			} else {
				resultIDs = nil
			}
		}

		// 处理 MinSize 查询
		if query.MinSize != nil {
			var sizeIDs []string
			c := sizeBucket.Cursor()
			for k, v := c.Last(); k != nil; k, v = c.Prev() {
				size, _ := strconv.ParseInt(string(k), 10, 64)
				if size < *query.MinSize {
					break
				}
				var ids []string
				if err := json.Unmarshal(v, &ids); err != nil {
					return err
				}
				sizeIDs = append(sizeIDs, ids...)
			}
			if len(sizeIDs) > 0 {
				if len(resultIDs) == 0 {
					resultIDs = sizeIDs
				} else {
					resultIDs = intersectIDs(resultIDs, sizeIDs)
				}
			} else {
				resultIDs = nil
			}
		}

		// 处理 Preview 查询
		if query.Preview != nil {
			previewKey := []byte(*query.Preview)
			if data := previewBucket.Get(previewKey); data != nil {
				var ids []string
				if err := json.Unmarshal(data, &ids); err != nil {
					return err
				}
				if len(resultIDs) == 0 {
					resultIDs = ids
				} else {
					resultIDs = intersectIDs(resultIDs, ids)
				}
			} else {
				resultIDs = nil
			}
		}

		return nil
	})

	if err != nil {
		b.logger.Error().Err(err).Msg("Failed to query files")
		return nil, err
	}

	if len(resultIDs) == 0 {
		return []*models.FileInfo{}, nil
	}

	// 按 Limit 和 Skip 过滤
	if query.Skip > 0 || query.Limit > 0 {
		start := query.Skip
		if start > len(resultIDs) {
			start = len(resultIDs)
		}
		end := start + query.Limit
		if query.Limit == 0 || end > len(resultIDs) {
			end = len(resultIDs)
		}
		resultIDs = resultIDs[start:end]
	}

	// 获取 FileInfo
	var fileInfos []*models.FileInfo
	err = b.db.View(func(tx *bbolt.Tx) error {
		fileBucket := tx.Bucket(bucketFileInfo)
		for _, id := range resultIDs {
			data := fileBucket.Get([]byte(id))
			if data == nil {
				continue
			}
			var fi models.FileInfo
			if err := json.Unmarshal(data, &fi); err != nil {
				b.logger.Error().Err(err).Str("id", id).Msg("Failed to unmarshal file info")
				continue
			}
			fileInfos = append(fileInfos, &fi)
		}
		return nil
	})

	if err != nil {
		b.logger.Error().Err(err).Msg("Failed to fetch file infos")
		return nil, err
	}

	return fileInfos, nil
}

// FindFilesByIDs 按 ID 批量查询 FileInfo
func (b *BoltDB) FindFilesByIDs(ids []string) ([]*models.FileInfo, error) {
	return b.FindFilesByQuery(Query{IDs: ids})
}

// GetAllFileInfos 获取所有 FileInfo（用于 Scan）
func (b *BoltDB) GetAllFileInfos() ([]*models.FileInfo, error) {
	var fileInfos []*models.FileInfo
	err := b.db.View(func(tx *bbolt.Tx) error {
		fileBucket := tx.Bucket(bucketFileInfo)
		return fileBucket.ForEach(func(k, v []byte) error {
			var fi models.FileInfo
			if err := json.Unmarshal(v, &fi); err != nil {
				b.logger.Error().Err(err).Str("id", string(k)).Msg("Failed to unmarshal file info")
				return nil
			}
			fileInfos = append(fileInfos, &fi)
			return nil
		})
	})
	if err != nil {
		b.logger.Error().Err(err).Msg("Failed to get all file infos")
		return nil, err
	}
	return fileInfos, nil
}

// 辅助函数：从 ID 列表中移除指定 ID
func removeID(ids []string, id string) []string {
	var result []string
	for _, i := range ids {
		if i != id {
			result = append(result, i)
		}
	}
	return result
}

// 辅助函数：计算两个 ID 列表的交集
func intersectIDs(a, b []string) []string {
	set := make(map[string]bool)
	for _, id := range a {
		set[id] = true
	}
	var result []string
	for _, id := range b {
		if set[id] {
			result = append(result, id)
		}
	}
	return result
}
