package previewer

import (
	"bytes"
	"fmt"
	"goclean/config"
	"image"
	"image/jpeg"
	"os"
	"os/exec"
	"path"
	"time"
)

func readPdf(pdfPath string) (image.Image, error) {
	// 验证 PDF 文件是否存在
	if _, err := os.Stat(pdfPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("PDF 文件不存在: %s", pdfPath)
	}

	// 构造临时文件路径
	tempFilePrefix := path.Join(config.GocleanPath, config.PreviewFolderName, "tmp")
	tempFilePath := tempFilePrefix + ".jpg"

	// 确保临时文件所在的目录存在
	tempDir := path.Dir(tempFilePrefix)
	if err := os.MkdirAll(tempDir, 0755); err != nil {
		return nil, fmt.Errorf("创建临时目录失败: %v", err)
	}

	// 尝试读取第一页，失败则尝试第二页
	for page := 1; page <= 2; page++ {
		// 构造 pdftoppm 命令
		cmd := exec.Command("pdftoppm", "-f", fmt.Sprintf("%d", page), "-l", fmt.Sprintf("%d", page), "-jpeg", "-singlefile", pdfPath, tempFilePrefix)

		// 捕获 stderr 以便调试
		var stderr bytes.Buffer
		cmd.Stderr = &stderr

		// 启动命令
		if err := cmd.Start(); err != nil {
			return nil, fmt.Errorf("启动 pdftoppm 失败 (page %d): %v", page, err)
		}

		// 等待最多3秒，每0.5秒检查一次文件
		timeout := time.After(3 * time.Second)
		ticker := time.Tick(500 * time.Millisecond)
		fileGenerated := false

		for {
			select {
			case <-timeout:
				// 超时，杀死进程
				cmd.Process.Kill()
				return nil, fmt.Errorf("生成 JPEG 超时 (page %d)", page)
			case <-ticker:
				// 检查文件是否存在
				if _, err := os.Stat(tempFilePath); err == nil {
					fileGenerated = true
					break
				}
			}

			if fileGenerated {
				break
			}
		}

		// 等待命令完成
		if err := cmd.Wait(); err != nil {
			// 如果是第一页失败，继续尝试第二页
			if page == 1 {
				continue
			}
			return nil, fmt.Errorf("执行 pdftoppm 失败 (page %d): %v, stderr: %s", page, err, stderr.String())
		}

		// 读取临时文件内容
		imgData, err := os.ReadFile(tempFilePath)
		if err != nil {
			return nil, fmt.Errorf("读取临时文件失败 (page %d): %v", page, err)
		}

		// 确保临时文件在函数结束时被删除
		defer func() {
			if err := os.Remove(tempFilePath); err != nil {
				fmt.Printf("警告: 删除临时文件失败: %v\n", err)
			}
		}()

		// 如果读取到的数据为空
		if len(imgData) == 0 {
			if page == 1 {
				continue
			}
			return nil, fmt.Errorf("生成的 JPEG 文件为空: %s", tempFilePath)
		}

		// 解码 JPEG 数据为 image.Image
		img, err := jpeg.Decode(bytes.NewReader(imgData))
		if err != nil {
			if page == 1 {
				continue
			}
			return nil, fmt.Errorf("解码 JPEG 数据失败 (page %d): %v", page, err)
		}

		return img, nil
	}

	return nil, fmt.Errorf("无法生成预览: 第一页和第二页均失败")
}
