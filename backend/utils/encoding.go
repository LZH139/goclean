package utils

import (
	"archive/zip"
	"encoding/binary"
	"fmt"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
	"io"
	"strings"
	"unicode/utf8"
)

// decodeZipFileName 解码 ZIP 文件名
func DecodeZipFileName(f *zip.File) (string, error) {
	if f.Flags&0x800 != 0 {
		// UTF-8 编码
		return f.Name, nil
	}
	// 尝试 CP437 编码
	name, err := DecodeString(f.Name, unicode.UTF8)
	if err == nil && IsValidUTF8(name) {
		return name, nil
	}
	// 尝试 GBK 编码
	name, err = DecodeString(f.Name, simplifiedchinese.GBK)
	if err == nil && IsValidUTF8(name) {
		return name, nil
	}
	return f.Name, fmt.Errorf("failed to decode filename")
}

// decodeString 将字符串从指定编码转换为 UTF-8
func DecodeString(s string, enc encoding.Encoding) (string, error) {
	reader := transform.NewReader(strings.NewReader(s), enc.NewDecoder())
	result, err := io.ReadAll(reader)
	if err != nil {
		return "", err
	}
	return string(result), nil
}

// isValidUTF8 检查字符串是否为有效 UTF-8
func IsValidUTF8(s string) bool {
	return utf8.ValidString(s)
}

func Uint64ToBytes(n uint64) []byte {
	b := make([]byte, 8) // uint64 占用 8 字节
	binary.BigEndian.PutUint64(b, n)
	return b
}

func Uint32ToBytes(n uint32) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, n)
	return b
}

func BytesToUint32(b []byte) uint32 {
	return binary.BigEndian.Uint32(b)
}
