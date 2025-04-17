package cleaner

import "time"

// FileInfo stores information about a file
type FileInfo struct {
	Path       string
	Size       int64
	Name       string
	CreateTime time.Time
	ModTime    time.Time
	Hash       string
}

// FileType representation
type FileType struct {
	Extension string
	Count     int
	TotalSize int64
}

// GoClean main structure
type GoClean struct {
	RootDir            string
	Files              []FileInfo
	DuplicateGroups    map[string][]FileInfo
	FileTypes          map[string]*FileType
	TotalSize          int64
	SimilarImagesDir   string
	SimilarImageGroups [][]FileInfo
}

// NewGoClean creates a new GoClean instance
func NewGoClean(rootDir string) *GoClean {
	return &GoClean{
		RootDir:          rootDir,
		Files:            []FileInfo{},
		DuplicateGroups:  make(map[string][]FileInfo),
		FileTypes:        make(map[string]*FileType),
		TotalSize:        0,
		SimilarImagesDir: "check-similarity",
	}
}
