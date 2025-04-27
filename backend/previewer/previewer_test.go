package previewer

import (
	"fmt"
	"image/jpeg"
	"os"
	"testing"
)

// TestFilePreviewer 测试 FilePreviewer 的预览生成功能
func TestFilePreviewer(t *testing.T) {
	//previewer := NewFilePreviewer("./preview")

	//filePath := "/Users/lzh/Downloads/Documents/2020/其他文件/1_3118004649刘志杭副本(2)(1).docx"
	filePath := "/Users/lzh/Downloads/Documents/2020/其他文件/1_计协干事报名收集表（第一部分）.xlsx"
	//filePath := "/Users/lzh/Downloads/Documents/2020/课程资料/大三下/大数据可视化分析/教材自带课件/第 1 章 数据分析与可视化概述新.pptx"

	str, err := readOfficeFiles(filePath, "xlsx")
	if err != nil {
		fmt.Println(err.Error())
	}

	fmt.Println(str)
}

// TestReadPdfPipe 测试 pdftoppm 是否支持通过管道读取 JPEG 数据
func TestReadPdfPipe(t *testing.T) {
	// 测试 PDF 文件路径（替换为实际有效的 PDF 文件路径）
	pdfPath := "/Users/lzh/Downloads/Documents/2020/其他文件/1_3118004649刘志杭.pdf" // 请确保此文件存在且有效

	img, err := readPdf(pdfPath)
	if err != nil {
		fmt.Println(err.Error())
	}

	outputFile, err := os.Create("test.jpg")
	if err != nil {
		fmt.Println(err.Error())
	}
	defer outputFile.Close()

	// 使用 jpeg.Encode 将 img 编码并保存为 test.jpg
	err = jpeg.Encode(outputFile, img, nil)
	if err != nil {
		fmt.Println(err.Error())
	}

	fmt.Println("图像已成功保存为 test.jpg")
}
