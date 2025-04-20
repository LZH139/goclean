package imageReader

import (
	"fmt"
	"image/jpeg"
	"os"
	"testing"
)

// TestFilePreviewer 测试 FilePreviewer 的预览生成功能
func TestFilePreviewer(t *testing.T) {
	//previewer := NewFilePreviewer("./preview")

	filePath := "/Users/lzh/workspace/goclean/backend/imageReader/IMG_20200424_194325.jpg"

	preview, err := ClearPreview(filePath)
	if err != nil {
		fmt.Println(err.Error())
	}

	outFile, err := os.Create("preview.jpg")
	if err != nil {
		fmt.Println("无法创建文件:", err)
		return
	}
	defer outFile.Close()

	err = jpeg.Encode(outFile, preview, &jpeg.Options{Quality: 85})
	if err != nil {
		fmt.Println("保存图像失败:", err)
		return
	}

	//fmt.Println(utils.PathToUUID(filePath).String())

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
