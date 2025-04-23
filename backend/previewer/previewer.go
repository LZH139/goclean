package previewer

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/xml"
	"fmt"
	"github.com/bodgit/sevenzip"
	"github.com/disintegration/imaging"
	"github.com/gabriel-vasile/mimetype"
	"github.com/google/uuid"
	"github.com/nwaples/rardecode"
	"github.com/tealeg/xlsx"
	"goclean/config"
	"goclean/log"
	"goclean/utils"
	"image"
	"image/jpeg"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type TreeNode struct {
	Name     string
	Children map[string]*TreeNode
	IsDir    bool
}

// FilePreviewer 文件预览生成器
type FilePreviewer struct {
	PreviewPath string
}

// NewFilePreviewer 创建新的预览生成器
func NewFilePreviewer(previewPath string) *FilePreviewer {
	if err := os.MkdirAll(previewPath, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create preview directory: %v\n", err)
	}
	return &FilePreviewer{
		PreviewPath: previewPath,
	}
}

// GeneratePreview 生成预览并返回唯一文件名
func (fp *FilePreviewer) GeneratePreview(filePath string) (string, error) {
	mtype, err := mimetype.DetectFile(filePath)
	if err != nil {
		return "", fmt.Errorf("detect MIME type failed: %v", err)
	}

	switch {
	case mtype.Is("image/jpeg"),
		mtype.Is("image/png"),
		mtype.Is("image/gif"),
		mtype.Is("image/bmp"):
		return fp.handleImage(filePath)

	case mtype.Is("video/mp4") && !mtype.Is("audio/mp4"): // 明确排除音频
		return fp.handleVideo(filePath)

	case mtype.Is("video/x-msvideo"),
		mtype.Is("video/x-matroska"),
		mtype.Is("video/quicktime"):
		return fp.handleVideo(filePath)

	case mtype.Is("application/pdf"):
		return fp.handlePDF(filePath)

	case mtype.Is("application/epub+zip"):
		return fp.handleEPUB(filePath)

	case mtype.Is("application/vnd.openxmlformats-officedocument.wordprocessingml.document"):
		return fp.handleDocx(filePath)

	case mtype.Is("application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"):
		return fp.handleXLSX(filePath)

	case mtype.Is("application/vnd.openxmlformats-officedocument.presentationml.presentation"):
		return fp.handlePPTX(filePath)

	case strings.HasPrefix(mtype.String(), "text/"):
		return fp.handlePlainText(filePath)
	case mtype.Is("application/zip"):
		return fp.handleZip(filePath)

	case mtype.Is("application/x-rar-compressed"):
		return fp.handleRar(filePath)

	case mtype.Is("application/x-7z-compressed"):
		return fp.handle7z(filePath)

	case mtype.Is("application/gzip"):
		if strings.HasSuffix(strings.ToLower(filePath), ".tar.gz") ||
			strings.HasSuffix(strings.ToLower(filePath), ".tgz") {
			return fp.handleTarGz(filePath)
		}
		return "", nil

	default:
		return "", nil
	}
}

func (fp *FilePreviewer) GenerateClearPreview(filePath string) (image.Image, error) {
	// Detect MIME type of the file
	mtype, err := mimetype.DetectFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("detect MIME type failed: %v", err)
	}

	switch {
	case mtype.Is("image/jpeg"), mtype.Is("image/png"), mtype.Is("image/gif"), mtype.Is("image/bmp"):
		return fp.handleImageClearPreview(filePath)
	case mtype.Is("video/mp4"), mtype.Is("video/x-msvideo"), mtype.Is("video/x-matroska"), mtype.Is("video/quicktime"):
		return fp.handleVideoClearPreview(filePath)
	case mtype.Is("application/pdf"):
		return fp.handlePDFClearPreview(filePath)
	default:
		return nil, fmt.Errorf("unsupported file type: %s", mtype.String())
	}
}

// handleImageClearPreview processes image files.
func (fp *FilePreviewer) handleImageClearPreview(path string) (image.Image, error) {
	img, err := imaging.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open image failed: %v", err)
	}

	return fp.compressImage(img)
}

// handleVideoClearPreview processes video files using ffmpeg.
func (fp *FilePreviewer) handleVideoClearPreview(path string) (image.Image, error) {
	// Verify file existence
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, fmt.Errorf("file does not exist: %s", path)
	}

	// Use ffprobe to check file validity
	cmd := exec.Command("ffprobe", "-show_streams", path)
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("invalid video file: %v", err)
	}

	// Create temporary output file path
	tempOutput := path + "_temp.jpg"

	// Use ffmpeg command to extract thumbnail
	cmd = exec.Command("ffmpeg",
		"-i", path,
		"-vf", "thumbnail",
		"-frames:v", "1",
		"-f", "image2",
		"-c:v", "mjpeg",
		"-pix_fmt", "yuvj420p",
		"-color_range", "jpeg",
		"-y",                 // Force overwrite output file
		"-loglevel", "error", // Only show error logs
		tempOutput,
	)

	// Capture stderr
	stderrBuf := new(bytes.Buffer)
	cmd.Stderr = stderrBuf

	// Execute ffmpeg command
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ffmpeg error: %v, stderr: %s", err, stderrBuf.String())
	}

	// Read the generated image file
	imgFile, err := os.Open(tempOutput)
	if err != nil {
		return nil, fmt.Errorf("failed to open thumbnail: %v", err)
	}
	defer imgFile.Close()

	// Decode image
	img, _, err := image.Decode(imgFile)
	if err != nil {
		return nil, fmt.Errorf("image decode error: %v", err)
	}

	// Remove temporary file
	os.Remove(tempOutput)

	return fp.compressImage(img)
}

// handlePDFClearPreview processes PDF files using go-fitz.
func (fp *FilePreviewer) handlePDFClearPreview(path string) (image.Image, error) {
	// Generate a temporary file path for the output image from pdftoppm
	uniqueID := uuid.New().String()
	tempDir := os.TempDir()
	tempImagePath := filepath.Join(tempDir, uniqueID+".ppm")

	// Run pdftoppm to convert the first page of the PDF to a PPM image
	cmd := exec.Command("pdftoppm", "-f", "1", "-l", "1", "-singlefile", path, tempImagePath[:len(tempImagePath)-4])
	err := cmd.Run()
	if err != nil {
		return nil, fmt.Errorf("pdftoppm failed: %v", err)
	}

	// Open the generated PPM image
	imgFile, err := os.Open(tempImagePath)
	if err != nil {
		os.Remove(tempImagePath) // Clean up temporary file
		return nil, fmt.Errorf("open PPM image failed: %v", err)
	}
	defer imgFile.Close()

	// Decode the PPM image
	img, _, err := image.Decode(imgFile)
	if err != nil {
		os.Remove(tempImagePath) // Clean up temporary file
		return nil, fmt.Errorf("decode PPM image failed: %v", err)
	}

	// Clean up the temporary PPM file
	os.Remove(tempImagePath)

	// Compress the image using the existing compressImage function
	return fp.compressImage(img)
}

// compressImage resizes and compresses the image to fit within size constraints.
func (fp *FilePreviewer) compressImage(img image.Image) (image.Image, error) {
	// Calculate resized dimensions while maintaining aspect ratio
	bounds := img.Bounds()
	aspectRatio := float64(bounds.Dx()) / float64(bounds.Dy())
	var newWidth, newHeight int

	if aspectRatio > 1 {
		newWidth = config.ClearPreviewSize
		newHeight = int(float64(config.ClearPreviewSize) / aspectRatio)
	} else {
		newHeight = config.ClearPreviewSize
		newWidth = int(float64(config.ClearPreviewSize) * aspectRatio)
	}

	// Resize image
	compressedImg := imaging.Resize(img, newWidth, newHeight, imaging.Lanczos)

	// Dynamically adjust JPEG quality to meet file size limit
	var buf bytes.Buffer
	quality := config.InitJPEGQuality

	for {
		buf.Reset()
		err := jpeg.Encode(&buf, compressedImg, &jpeg.Options{Quality: quality})
		if err != nil {
			return nil, fmt.Errorf("jpeg encode failed: %v", err)
		}

		if buf.Len() <= config.MaxFileSize || quality <= 5 {
			break
		}

		quality -= 5
		if quality < 1 {
			quality = 1
		}
	}

	// Decode the compressed JPEG back to image.Image
	finalImg, err := jpeg.Decode(&buf)
	if err != nil {
		return nil, fmt.Errorf("jpeg decode failed: %v", err)
	}

	return finalImg, nil
}

func (fp *FilePreviewer) handleZip(filePath string) (string, error) {
	r, err := zip.OpenReader(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to open ZIP: %w", err)
	}
	defer r.Close()

	root := &TreeNode{Name: "", Children: make(map[string]*TreeNode), IsDir: true}

	for _, f := range r.File {
		path := strings.TrimPrefix(f.Name, "./")
		parts := strings.Split(path, "/")
		current := root

		for i, part := range parts {
			if part == "" {
				continue
			}

			isDir := f.FileInfo().IsDir() || i < len(parts)-1
			if node, exists := current.Children[part]; exists {
				current = node
			} else {
				newNode := &TreeNode{
					Name:     part,
					Children: make(map[string]*TreeNode),
					IsDir:    isDir,
				}
				current.Children[part] = newNode
				current = newNode
			}
		}
	}

	return fp.saveTree(filePath, root)
}

func (fp *FilePreviewer) handleRar(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("open RAR failed: %w", err)
	}
	defer f.Close()

	rr, err := rardecode.NewReader(f, "")
	if err != nil {
		return "", fmt.Errorf("read RAR failed: %w", err)
	}

	root := &TreeNode{Name: "", Children: make(map[string]*TreeNode), IsDir: true}

	for {
		hdr, err := rr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("read RAR entry failed: %w", err)
		}

		path := strings.TrimPrefix(hdr.Name, "./")
		parts := strings.Split(path, "/")
		current := root

		for i, part := range parts {
			if part == "" {
				continue
			}

			isDir := hdr.IsDir || i < len(parts)-1
			if node, exists := current.Children[part]; exists {
				current = node
			} else {
				newNode := &TreeNode{
					Name:     part,
					Children: make(map[string]*TreeNode),
					IsDir:    isDir,
				}
				current.Children[part] = newNode
				current = newNode
			}
		}
	}

	return fp.saveTree(filePath, root)
}

func (fp *FilePreviewer) handle7z(filePath string) (string, error) {
	sz, err := sevenzip.OpenReader(filePath)
	if err != nil {
		return "", fmt.Errorf("open 7z failed: %w", err)
	}
	defer sz.Close()

	root := &TreeNode{Name: "", Children: make(map[string]*TreeNode), IsDir: true}

	for _, f := range sz.File {
		path := strings.TrimPrefix(f.Name, "./")
		parts := strings.Split(path, "/")
		current := root

		for i, part := range parts {
			if part == "" {
				continue
			}

			isDir := f.FileInfo().IsDir() || i < len(parts)-1
			if node, exists := current.Children[part]; exists {
				current = node
			} else {
				newNode := &TreeNode{
					Name:     part,
					Children: make(map[string]*TreeNode),
					IsDir:    isDir,
				}
				current.Children[part] = newNode
				current = newNode
			}
		}
	}

	return fp.saveTree(filePath, root)
}

func (fp *FilePreviewer) handleTarGz(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("open file failed: %w", err)
	}
	defer f.Close()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return "", fmt.Errorf("create gzip reader failed: %w", err)
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	root := &TreeNode{Name: "", Children: make(map[string]*TreeNode), IsDir: true}

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("tar read error: %w", err)
		}

		path := strings.TrimPrefix(hdr.Name, "./")
		parts := strings.Split(path, "/")
		current := root

		for i, part := range parts {
			if part == "" {
				continue
			}

			isDir := hdr.Typeflag == tar.TypeDir || i < len(parts)-1
			if node, exists := current.Children[part]; exists {
				current = node
			} else {
				newNode := &TreeNode{
					Name:     part,
					Children: make(map[string]*TreeNode),
					IsDir:    isDir,
				}
				current.Children[part] = newNode
				current = newNode
			}
		}
	}

	return fp.saveTree(filePath, root)
}

func (fp *FilePreviewer) buildTree(builder *strings.Builder, node *TreeNode, prefix string, isLast bool) {
	if node.Name != "" {
		if isLast {
			builder.WriteString(prefix + "└── " + node.Name)
			if node.IsDir {
				builder.WriteString("/")
			}
			builder.WriteString("\n")
			prefix += "    "
		} else {
			builder.WriteString(prefix + "├── " + node.Name)
			if node.IsDir {
				builder.WriteString("/")
			}
			builder.WriteString("\n")
			prefix += "│   "
		}
	}

	children := make([]*TreeNode, 0, len(node.Children))
	for _, child := range node.Children {
		children = append(children, child)
	}
	sort.Slice(children, func(i, j int) bool {
		return children[i].Name < children[j].Name
	})

	for i, child := range children {
		isLastChild := i == len(children)-1
		fp.buildTree(builder, child, prefix, isLastChild)
	}
}

func (fp *FilePreviewer) handlePlainText(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	var lines []string
	for scanner.Scan() && len(lines) < config.MaxTextLines {
		lines = append(lines, scanner.Text())
	}
	return fp.saveText(filePath, strings.Join(lines, "\n"))
}

func (fp *FilePreviewer) handlePPTX(filePath string) (string, error) {
	const (
		slidePathPrefix = "ppt/slides/slide"
		drawingMLNS     = "http://schemas.openxmlformats.org/drawingml/2006/main"
	)

	// 打开PPTX文件作为zip包
	r, err := zip.OpenReader(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to open PPTX file: %w", err)
	}
	defer r.Close()

	// 收集所有幻灯片文件
	var slides []*zip.File
	for _, f := range r.File {
		if strings.HasPrefix(f.Name, slidePathPrefix) && strings.HasSuffix(f.Name, ".xml") {
			slides = append(slides, f)
		}
	}

	var content strings.Builder
	lineCount := 0

	// 处理每个幻灯片
	for _, slideFile := range slides {
		rc, err := slideFile.Open()
		if err != nil {
			return "", fmt.Errorf("failed to open slide %q: %w", slideFile.Name, err)
		}

		decoder := xml.NewDecoder(rc)
		for {
			token, err := decoder.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				rc.Close()
				return "", fmt.Errorf("XML decoding error in %q: %w", slideFile.Name, err)
			}

			// 处理开始元素
			se, ok := token.(xml.StartElement)
			if !ok {
				continue
			}

			// 检查是否为文本元素
			if se.Name.Space == drawingMLNS && se.Name.Local == "t" {
				var textElem struct {
					Text string `xml:",chardata"`
				}
				if err := decoder.DecodeElement(&textElem, &se); err != nil {
					rc.Close()
					return "", fmt.Errorf("failed to decode text element: %w", err)
				}

				// 处理并添加文本内容
				if text := strings.TrimSpace(textElem.Text); text != "" {
					lines := strings.Split(text, "\n")
					for _, line := range lines {
						if trimmed := strings.TrimSpace(line); trimmed != "" {
							content.WriteString(trimmed + "\n")
							lineCount++
							if lineCount >= config.MaxTextLines {
								rc.Close()
								return fp.saveText(filePath, content.String())
							}
						}
					}
				}
			}
		}
		rc.Close()
	}

	// 截断到最大行数
	finalContent := strings.TrimSpace(content.String())
	lines := strings.Split(finalContent, "\n")
	if len(lines) > config.MaxTextLines {
		lines = lines[:config.MaxTextLines]
	}
	return fp.saveText(filePath, strings.Join(lines, "\n"))
}

func (fp *FilePreviewer) handleEPUB(filePath string) (string, error) {
	reader := NewEPubReader()
	content, err := reader.ReadFirstNLines(filePath, config.MaxTextLines)
	if err != nil {
		return "", err
	}

	return fp.saveText(filePath, content)
}

type Paragraph struct {
	XMLName  xml.Name `xml:"p"`
	TextRuns []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}

func (fp *FilePreviewer) handleDocx(filePath string) (string, error) {
	// Open the DOCX file as a zip archive
	r, err := zip.OpenReader(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to open DOCX file: %w", err)
	}
	defer r.Close()

	// Find document.xml in the zip archive
	var documentXML *zip.File
	for _, f := range r.File {
		if f.Name == "word/document.xml" {
			documentXML = f
			break
		}
	}
	if documentXML == nil {
		return "", fmt.Errorf("word/document.xml not found in DOCX file")
	}

	// Open document.xml
	rc, err := documentXML.Open()
	if err != nil {
		return "", fmt.Errorf("failed to open document.xml: %w", err)
	}
	defer rc.Close()

	// Decode XML and read up to 20 paragraphs
	var lines []string
	decoder := xml.NewDecoder(rc)
	paragraphCount := 0

	for paragraphCount < config.MaxTextLines {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("error decoding XML: %w", err)
		}

		// Process paragraph elements
		if start, ok := token.(xml.StartElement); ok && start.Name.Local == "p" {
			var p Paragraph
			if err := decoder.DecodeElement(&p, &start); err != nil {
				return "", fmt.Errorf("error decoding paragraph: %w", err)
			}

			var paragraphText strings.Builder
			for _, run := range p.TextRuns {
				paragraphText.WriteString(run.Text)
			}
			if text := strings.TrimSpace(paragraphText.String()); text != "" {
				lines = append(lines, text)
				paragraphCount++
			}
		}
	}

	// Join lines and save
	return fp.saveText(filePath, strings.Join(lines, "\n"))
}

func (fp *FilePreviewer) handleXLSX(filePath string) (string, error) {
	xlFile, err := xlsx.OpenFile(filePath)
	if err != nil {
		return "", err
	}

	var content strings.Builder
	for _, sheet := range xlFile.Sheets {
		for _, row := range sheet.Rows {
			var cells []string
			for _, cell := range row.Cells {
				cells = append(cells, cell.String())
			}
			content.WriteString(strings.Join(cells, "\t") + "\n")

			lines := strings.Split(content.String(), "\n")
			if len(lines) > config.MaxTextLines {
				return fp.saveText(filePath, strings.Join(lines[:config.MaxTextLines], "\n"))
			}
		}
	}

	lines := strings.Split(content.String(), "\n")
	if len(lines) > config.MaxTextLines {
		lines = lines[:config.MaxTextLines]
	}
	return fp.saveText(filePath, strings.Join(lines, "\n"))
}

func (fp *FilePreviewer) handleImage(filePath string) (string, error) {
	img, err := imaging.Open(filePath)
	if err != nil {
		return "", err
	}

	return fp.saveImage(filePath, img)
}

func (fp *FilePreviewer) handleVideo(filePath string) (string, error) {
	// 验证文件是否存在
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return "", fmt.Errorf("file does not exist: %s", filePath)
	}

	// 使用 ffprobe 检查文件基本信息
	cmd := exec.Command("ffprobe", "-show_streams", filePath)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("invalid video file: %w", err)
	}

	// 创建临时输出文件路径
	uniqueID := utils.PathToUUID(filePath).String()
	tempOutput := filepath.Join(fp.PreviewPath, uniqueID+"_temp.jpg")

	// 使用 ffmpeg 命令提取视频中间部分的缩略图
	cmd = exec.Command("ffmpeg",
		"-i", filePath,
		"-vf", "thumbnail",
		"-frames:v", "1",
		"-f", "image2",
		"-c:v", "mjpeg",
		"-pix_fmt", "yuvj420p",
		"-color_range", "jpeg",
		"-y",                 // 强制覆盖输出文件
		"-loglevel", "error", // 只显示错误日志
		tempOutput,
	)

	// 捕获标准错误输出
	stderrBuf := new(bytes.Buffer)
	cmd.Stderr = stderrBuf

	// 执行 ffmpeg 命令
	if err := cmd.Run(); err != nil {
		log.Error().
			Str("filePath", filePath).
			Str("stderr", stderrBuf.String()).
			Err(err).
			Msg("视频缩略图生成失败")
		return "", fmt.Errorf("ffmpeg error: %w", err)
	}

	// 读取生成的图像文件
	imgFile, err := os.Open(tempOutput)
	if err != nil {
		return "", fmt.Errorf("failed to open thumbnail: %w", err)
	}
	defer imgFile.Close()

	// 解码图像
	img, _, err := image.Decode(imgFile)
	if err != nil {
		log.Error().
			Str("filePath", filePath).
			Err(err).
			Msg("图片解码失败")
		return "", fmt.Errorf("image decode error: %w", err)
	}

	// 删除临时文件
	os.Remove(tempOutput)

	return fp.saveImage(filePath, img)
}

func (fp *FilePreviewer) handlePDF(filePath string) (string, error) {
	// Generate a temporary file path for the output image from pdftoppm
	uniqueID := uuid.New().String()
	tempImagePath := filepath.Join(fp.PreviewPath, uniqueID+".ppm")

	// Run pdftoppm to convert the first page of the PDF to a PPM image
	cmd := exec.Command("pdftoppm", "-f", "1", "-l", "1", "-singlefile", filePath, tempImagePath[:len(tempImagePath)-4])
	err := cmd.Run()
	if err != nil {
		return "", err
	}

	// Open the generated PPM image
	imgFile, err := os.Open(tempImagePath)
	if err != nil {
		os.Remove(tempImagePath) // Clean up temporary file
		return "", err
	}
	defer imgFile.Close()

	img, _, err := image.Decode(imgFile)
	if err != nil {
		os.Remove(tempImagePath) // Clean up temporary file
		return "", err
	}

	// Clean up the temporary PPM file
	os.Remove(tempImagePath)

	// Save the image using the existing saveImage function
	return fp.saveImage(filePath, img)
}

func (fp *FilePreviewer) saveImage(path string, img image.Image) (string, error) {
	uniqueID := utils.PathToUUID(path).String()
	previewFileName := uniqueID + ".jpg"
	previewFilePath := filepath.Join(fp.PreviewPath, previewFileName)

	file, err := os.Create(previewFilePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	// 计算缩放后的尺寸，保持原图像长宽比
	bounds := img.Bounds()
	aspectRatio := float64(bounds.Dx()) / float64(bounds.Dy())
	var newWidth, newHeight int

	if aspectRatio > 1 {
		// 宽图：宽度设为 PreviewSize，高度按比例计算
		newWidth = config.PreviewSize
		newHeight = int(float64(config.PreviewSize) / aspectRatio)
	} else {
		// 高图或正方形：高度设为 PreviewSize，宽度按比例计算
		newHeight = config.PreviewSize
		newWidth = int(float64(config.PreviewSize) * aspectRatio)
	}

	// 缩放图像，保持长宽比，使用 Lanczos 滤波器
	compressedImg := imaging.Resize(img, newWidth, newHeight, imaging.Lanczos)

	// 将图像编码为 JPEG 格式
	err = jpeg.Encode(file, compressedImg, &jpeg.Options{Quality: config.JPEGQuality})
	if err != nil {
		return "", err
	}

	return previewFileName, nil
}

func (fp *FilePreviewer) saveText(path string, text string) (string, error) {
	uniqueID := utils.PathToUUID(path).String()
	previewFileName := uniqueID + ".txt"
	previewFilePath := filepath.Join(fp.PreviewPath, previewFileName)

	file, err := os.Create(previewFilePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	_, err = file.WriteString(text)
	if err != nil {
		return "", err
	}

	return previewFileName, nil
}

func (fp *FilePreviewer) saveTree(filePath string, root *TreeNode) (string, error) {
	var builder strings.Builder
	fp.buildTree(&builder, root, "", true)
	return fp.saveText(filePath, strings.TrimSpace(builder.String()))
}
