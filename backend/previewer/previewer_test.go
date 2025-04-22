package previewer

import (
	"fmt"
	"testing"
)

// TestFilePreviewer 测试 FilePreviewer 的预览生成功能
func TestFilePreviewer(t *testing.T) {
	//previewer := NewFilePreviewer("./preview")

	filePath := "/Users/lzh/workspace/goclean/backend/previewer/柏杨白话版资治通鉴 (柏杨) (Z-Library).epub"

	reader := NewEPubReader()
	content, err := reader.ReadFirstNLines(filePath, 10)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}

	fmt.Println("First 10 lines:")
	fmt.Println(content)
}
