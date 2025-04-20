package models

// FileGroupResponse 对应前端的FileGroup接口
type FileGroupResponse struct {
	ID        int                `json:"id"`
	Name      string             `json:"name"`
	FileInfos []FileInfoResponse `json:"fileInfos"`
}

// FileInfoResponse 对应前端的FileInfo接口
type FileInfoResponse struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	ModifiedTime string `json:"modifiedTime"`
	Path         string `json:"path"`
	Preview      string `json:"preview"`
	Type         string `json:"type"`
	SizeInBytes  int64  `json:"sizeInBytes"`
}

type FileDistribution struct {
	Files           int               `json:"files"`
	SizeInBytes     int64             `json:"sizeInBytes"`
	FileTypePieData []FileTypePieData `json:"fileTypePieData"`
}

type FileTypePieData struct {
	Extension   string  `json:"extension"`
	Files       int     `json:"files"`
	Percentage  float64 `json:"percentage"`
	SizeInBytes int64   `json:"sizeInBytes"`
}
