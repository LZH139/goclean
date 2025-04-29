package utils

import (
	"fmt"
	"testing"
)

// TestFilePreviewer 测试 FilePreviewer 的预览生成功能
func TestFilePreviewer(t *testing.T) {
	// 生成 UUID
	//fmt.Println(CalculateFileHash("/Users/lzh/Downloads/Documents/2020/其他文件/1_3118004649刘志杭.pdf"))
	//tree := art.New()
	//
	//// Insert key-value pairs into the tree
	//tree.Insert(art.Key("apple"), 32)
	//tree.Insert(art.Key("banana"), []byte{1, 2})
	//tree.Insert(art.Key("cherry"), "A small red fruit")
	//tree.Insert(art.Key("date"), "A sweet brown fruit")
	//
	//fmt.Println("tree.Size()", tree.Size())
	//
	//// Search for a value by key
	//if value, found := tree.Search(art.Key("banana")); found {
	//	fmt.Println("Found:", value)
	//} else {
	//	fmt.Println("Key not found")
	//}

	fmt.Println(Uint32ToBytes(143525243))
}
