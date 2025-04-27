package utils

import (
	"encoding/base64"
	"github.com/google/uuid"
	"strings"
)

func GenerateShortID() string {
	// 生成 UUID
	uid := uuid.New()

	// 转换为 []byte 并编码为 Base64
	base64UUID := base64.URLEncoding.EncodeToString(uid[:])

	// 去除 Base64 编码中的填充符 `=`
	shortID := strings.TrimRight(base64UUID, "=")

	// 返回生成的短 ID
	return shortID
}
