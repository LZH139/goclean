package previewer

import (
	"fmt"
	"goclean/utils"
	"testing"
)

// TestFilePreviewer 测试 FilePreviewer 的预览生成功能
func TestFilePreviewer(t *testing.T) {
	//previewer := NewFilePreviewer("./preview")

	filePath := "/Users/lzh/workspace/goclean/backend/previewer/1、工商、人力、会计(合照)-8x46-.jpg"

	fmt.Println(utils.PathToUUID(filePath).String())

	//img, err := image.OpenImage(filePath)
	//if err != nil {
	//	fmt.Println(err.Error())
	//}
	//
	//previewer.saveImage2(filePath, img)
	//// 验证文件是否存在
	//if _, err := os.Stat(filePath); os.IsNotExist(err) {
	//	t.Fatalf("文件不存在: %s", filePath)
	//}
	//
	//// 生成预览
	//id, err := previewer.GeneratePreview(filePath)
	//if err != nil {
	//	t.Fatalf("生成预览失败: %v", err)
	//}
	//
	//fmt.Println("id", id)
}
