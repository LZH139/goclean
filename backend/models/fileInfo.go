package models

import (
	"fmt"
	"goclean/utils"
	"time"
)

type FileSummary struct {
	ID   string
	Path string
	Hash string
}

type Preview struct {
	Type string `json:"type"`
	Data []byte `json:"data"`
}

func (p *Preview) Compress() error {
	if len(p.Data) > 0 {
		compressedData, err := utils.Compress(p.Data)
		if err != nil {
			return fmt.Errorf("failed to compress preview data: %w", err)
		}
		p.Data = compressedData
	}
	return nil
}

func (p *Preview) Size() int64 {
	var size int64

	// 计算 Type 字符串的大小
	size += int64(len(p.Type)) + 16 // Type 字符串

	// 计算 Data 字节数组的大小
	size += int64(len(p.Data)) + 16 // Data 字节数组

	return size
}

type FileInfo struct {
	ID      string `storm:"id"`
	Name    string
	Path    string    `storm:"index"`
	ModTime time.Time `storm:"index"`
	Size    int64     `storm:"index"`
	Type    string
	Preview Preview

	Hash string `storm:"index"`
	Icon uint64 `storm:"index"`

	IsDelete bool
}

func (f *FileInfo) String() string {
	return fmt.Sprintf(`FileInfo{
  ID:        %q,
  Name:      %q,
  Path:      %q,
  Size:      %d,
  Type:      %q,
  ModTime:   %q,
  Hash:      %q,
  Icon:      %d,
  IsDelete:  %v,
  Preview: {
    Type: %q,
    DataSize: %d bytes
  },
}`,
		f.ID,
		f.Name,
		f.Path,
		f.Size,
		f.Type,
		f.ModTime.Format(time.RFC3339),
		f.Hash,
		f.Icon,
		f.IsDelete,
		f.Preview.Type,
		len(f.Preview.Data),
	)
}

func (f *FileInfo) Mem() int64 {
	var size int64

	// 计算 Name, Path, Type, Hash 字符串字段的大小
	size += int64(len(f.Name)) + 16 // Name 字符串
	size += int64(len(f.Path)) + 16 // Path 字符串
	size += int64(len(f.Type)) + 16 // Type 字符串
	size += int64(len(f.Hash)) + 16 // Hash 字符串

	// 计算整型字段（int64 类型）
	size += 8 // Size 字段
	size += 8 // Icon 字段

	// 计算 time.Time 字段的大小
	size += 24 // ModTime 字段

	// 计算 Preview 字段的大小
	size += f.Preview.Size()

	// 计算 bool 字段的大小
	size += 8 // IsDelete 字段（bool 类型通常占 1 字节，但为了对齐，计算为 8 字节）

	return size
}
