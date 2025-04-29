package models

// FileGroupResponse 对应前端的FileGroup接口
type FileGroupResponse struct {
	ID        int                `json:"id"`
	Name      string             `json:"name"`
	FileInfos []FileInfoResponse `json:"fileInfos"`
}

// FileInfoResponse 对应前端的FileInfo接口
type FileInfoResponse struct {
	ID           uint32  `json:"id"`
	Name         string  `json:"name"`
	ModifiedTime string  `json:"modifiedTime"`
	Path         string  `json:"path"`
	Preview      Preview `json:"preview"`
	Type         string  `json:"type"`
	SizeInBytes  int64   `json:"sizeInBytes"`
}
