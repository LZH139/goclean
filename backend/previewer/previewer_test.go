package previewer

import (
	"bytes"
	"context"
	"fmt"
	"image/jpeg"
	"os/exec"
	"testing"
	"time"
)

// TestFilePreviewer 测试 FilePreviewer 的预览生成功能
func TestFilePreviewer(t *testing.T) {
	//previewer := NewFilePreviewer("./preview")

	filePath := "/Users/lzh/Downloads/Documents/2020/其他文件/1_3118004649刘志杭副本(2)(1).docx"

	str, err := readOfficeFiles(filePath, "docx")
	if err != nil {
		fmt.Println(err.Error())
	}

	fmt.Println(str)
}

// TestReadPdfPipe 测试 pdftoppm 是否支持通过管道读取 JPEG 数据
func TestReadPdfPipe(t *testing.T) {
	// 测试 PDF 文件路径（替换为实际有效的 PDF 文件路径）
	pdfPath := "/Users/lzh/Downloads/Documents/2020/课程资料/大创/攀登计划-基于优化深度卷积神经网络的图像组合识别智能控制系统.pdf" // 请确保此文件存在且有效

	// 检查 pdftoppm 是否可用
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm not found, skipping pipe test")
	}

	// 设置上下文和超时（10秒）
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 构造 pdftoppm 命令，使用管道输出
	args := []string{
		"-f", "1",
		"-l", "1",
		"-jpeg",
		"-jpegopt", "quality=50",
		"-singlefile",
		pdfPath,
		"pipe:",
	}
	cmd := exec.CommandContext(ctx, "pdftoppm", args...)

	// 获取 stdout 和 stderr 管道
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("Failed to get stdout pipe: %v", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	// 启动命令
	if err := cmd.Start(); err != nil {
		t.Fatalf("Failed to start pdftoppm: %v", err)
	}

	// 读取管道数据到缓冲区，限制最大大小（2MB）
	const maxBufferSize = 2 * 1024 * 1024
	var buf bytes.Buffer
	buf.Grow(maxBufferSize)
	n, err := buf.ReadFrom(stdout)
	if err != nil {
		cmd.Process.Kill()
		t.Fatalf("Failed to read stdout: %v", err)
	}

	// 等待命令完成
	if err := cmd.Wait(); err != nil {
		t.Fatalf("pdftoppm command failed: %v, stderr: %s", err, stderr.String())
	}

	// 检查是否收到数据
	if n == 0 {
		t.Fatal("No data received from pdftoppm pipe")
	}

	// 尝试解码 JPEG 数据
	img, err := jpeg.Decode(&buf)
	if err != nil {
		t.Fatalf("Failed to decode JPEG data: %v", err)
	}

	// 验证图像是否有效
	if img == nil {
		t.Fatal("Decoded image is nil")
	}

	// 检查图像尺寸（确保非空图像）
	bounds := img.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		t.Errorf("Invalid image dimensions: width=%d, height=%d", bounds.Dx(), bounds.Dy())
	}

	t.Logf("Successfully read and decoded JPEG from pipe: %d bytes, dimensions: %dx%d", n, bounds.Dx(), bounds.Dy())
}
