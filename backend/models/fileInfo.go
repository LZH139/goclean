package models

type FileSummary struct {
	ID   string
	Path string
	Hash string
}

type Preview struct {
	Type        string
	FullPreview []byte
	MiniPreview []byte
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
