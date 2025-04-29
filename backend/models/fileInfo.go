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

type FileInfo struct {
	ID      uint32
	Name    string
	Path    string
	ModTime int64
	Size    int64
	Type    string
	Preview Preview

	Hash uint64
	Icon uint64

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
		time.Unix(f.ModTime, 0).Format(time.RFC3339),
		f.Hash,
		f.Icon,
		f.IsDelete,
		f.Preview.Type,
		len(f.Preview.Data),
	)
}

func ToFileInfoPtrs(fileInfos []FileInfo) []*FileInfo {
	ptrs := make([]*FileInfo, len(fileInfos))
	for i, v := range fileInfos {
		ptrs[i] = &v
	}
	return ptrs
}
