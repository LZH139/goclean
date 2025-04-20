package previewer

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/xml"
	"fmt"
	"goclean/log"
	"goclean/utils"
	"image"
	"image/jpeg"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bodgit/sevenzip"
	"github.com/disintegration/imaging"
	"github.com/gabriel-vasile/mimetype"
	"github.com/gen2brain/go-fitz"
	"github.com/google/uuid"
	"github.com/nwaples/rardecode"
	"github.com/tealeg/xlsx"
	ffmpeg "github.com/u2takey/ffmpeg-go"
)

const (
	PreviewSize  = 128 // 预览图片尺寸
	JPEGQuality  = 75  // JPEG压缩质量
	MaxTextLines = 50  // 最大读取行数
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
	for scanner.Scan() && len(lines) < MaxTextLines {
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
							if lineCount >= MaxTextLines {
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
	if len(lines) > MaxTextLines {
		lines = lines[:MaxTextLines]
	}
	return fp.saveText(filePath, strings.Join(lines, "\n"))
}

func (fp *FilePreviewer) handleEPUB(filePath string) (string, error) {
	doc, err := fitz.New(filePath)
	if err != nil {
		return "", err
	}
	defer doc.Close()

	var content strings.Builder
	for i := 0; i < doc.NumPage(); i++ {
		text, err := doc.Text(i)
		if err != nil {
			return "", err
		}
		content.WriteString(text + "\n")

		lines := strings.Split(content.String(), "\n")
		if len(lines) >= MaxTextLines {
			return fp.saveText(filePath, strings.Join(lines[:MaxTextLines], "\n"))
		}
	}

	lines := strings.Split(content.String(), "\n")
	if len(lines) > MaxTextLines {
		lines = lines[:MaxTextLines]
	}

	return fp.saveText(filePath, strings.Join(lines, "\n"))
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

	for paragraphCount < 20 {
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
			if len(lines) > MaxTextLines {
				return fp.saveText(filePath, strings.Join(lines[:MaxTextLines], "\n"))
			}
		}
	}

	lines := strings.Split(content.String(), "\n")
	if len(lines) > MaxTextLines {
		lines = lines[:MaxTextLines]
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

	buf := bytes.NewBuffer(nil)
	stderrBuf := new(bytes.Buffer) // 新增 stderr 缓冲区

	err := ffmpeg.Input(filePath, ffmpeg.KwArgs{
		"format":          "mp4",
		"ignore_editlist": 1,
	}).
		Filter("thumbnail", ffmpeg.Args{}).
		Output("pipe:", ffmpeg.KwArgs{
			"vframes":     1,
			"format":      "image2",
			"vcodec":      "mjpeg",
			"update":      1,
			"pix_fmt":     "yuvj420p",
			"color_range": "jpeg",
		}).
		GlobalArgs("-err_detect", "ignore_err").
		GlobalArgs("-loglevel", "error"). // 只显示错误日志
		WithOutput(buf).                  // 标准输出到图像缓冲区
		WithErrorOutput(stderrBuf).       // 关键修改：错误输出到独立缓冲区
		OverWriteOutput().
		Run()

	if err != nil {
		// 使用 zerolog 记录结构化日志
		log.Error().
			Str("filePath", filePath).
			Str("stderr", stderrBuf.String()). // 记录 ffmpeg 原始错误输出
			Err(err).
			Msg("视频缩略图生成失败")
		return "", fmt.Errorf("ffmpeg error: %w", err)
	}

	img, _, err := image.Decode(buf)
	if err != nil {
		log.Error().
			Str("filePath", filePath).
			Err(err).
			Msg("图片解码失败")
		return "", fmt.Errorf("image decode error: %w", err)
	}

	return fp.saveImage(filePath, img)
}

func (fp *FilePreviewer) handlePDF(filePath string) (string, error) {
	doc, err := fitz.New(filePath)
	if err != nil {
		return "", err
	}
	defer doc.Close()

	img, err := doc.Image(0)
	if err != nil {
		return "", err
	}

	return fp.saveImage(filePath, img)
}

func (fp *FilePreviewer) saveImage(path string, img image.Image) (string, error) {
	uniqueID := utils.GenerateIDFromPath(path)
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
		newWidth = PreviewSize
		newHeight = int(float64(PreviewSize) / aspectRatio)
	} else {
		// 高图或正方形：高度设为 PreviewSize，宽度按比例计算
		newHeight = PreviewSize
		newWidth = int(float64(PreviewSize) * aspectRatio)
	}

	// 缩放图像，保持长宽比，使用 Lanczos 滤波器
	compressedImg := imaging.Resize(img, newWidth, newHeight, imaging.Lanczos)

	// 将图像编码为 JPEG 格式
	err = jpeg.Encode(file, compressedImg, &jpeg.Options{Quality: JPEGQuality})
	if err != nil {
		return "", err
	}

	return previewFileName, nil
}

func (fp *FilePreviewer) saveText(path string, text string) (string, error) {
	uniqueID := utils.GenerateIDFromPath(path)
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

// PreviewSize defines the maximum dimension for the preview image
// const PreviewSize = 800 // Adjust as needed
const TargetFileSize = 102400 // Target size ~100KB in bytes
const InitialJPEGQuality = 90 // Starting quality
const MinJPEGQuality = 50     // Minimum quality to prevent excessive degradation
const QualityStep = 5         // Step to decrease quality in each iteration

func (fp *FilePreviewer) saveImage2(img image.Image) (string, error) {
	uniqueID := uuid.New().String()
	previewFileName := uniqueID + ".jpg"
	previewFilePath := filepath.Join(fp.PreviewPath, previewFileName)

	// 计算缩放后的尺寸，保持原图像长宽比
	bounds := img.Bounds()
	aspectRatio := float64(bounds.Dx()) / float64(bounds.Dy())
	var newWidth, newHeight int
	if aspectRatio > 1 {
		// 宽图：宽度设为 PreviewSize，高度按比例计算
		newWidth = PreviewSize
		newHeight = int(float64(PreviewSize) / aspectRatio)
	} else {
		// 高图或正方形：高度设为 PreviewSize，宽度按比例计算
		newHeight = PreviewSize
		newWidth = int(float64(PreviewSize) * aspectRatio)
	}

	// 缩放图像，保持长宽比，使用 Lanczos 滤波器
	compressedImg := imaging.Resize(img, newWidth, newHeight, imaging.Lanczos)

	// 目标文件大小（100KB）
	targetSize := 100 * 1024

	// 使用二分查找法来找到合适的JPEG质量值
	minQuality := 30     // 最小质量
	maxQuality := 95     // 最大质量
	currentQuality := 85 // 初始质量值
	//bestQuality := currentQuality
	bestSize := 0
	bestData := []byte{}

	// 最多尝试8次以找到合适的质量值
	for i := 0; i < 8; i++ {
		var buf bytes.Buffer
		err := jpeg.Encode(&buf, compressedImg, &jpeg.Options{Quality: currentQuality})
		if err != nil {
			return "", err
		}

		currentSize := buf.Len()

		// 如果这个质量设置是迄今为止最接近目标大小的，就保存它
		if bestData == nil || math.Abs(float64(currentSize-targetSize)) < math.Abs(float64(bestSize-targetSize)) {
			//bestQuality = currentQuality
			bestSize = currentSize
			bestData = buf.Bytes()
		}

		// 检查是否已足够接近目标
		if currentSize > targetSize*95/100 && currentSize < targetSize*105/100 {
			break // 在目标的±5%范围内，就认为足够好了
		}

		// 调整质量值
		if currentSize > targetSize {
			maxQuality = currentQuality
			currentQuality = (minQuality + currentQuality) / 2
		} else {
			minQuality = currentQuality
			currentQuality = (maxQuality + currentQuality) / 2
		}
	}

	// 写入找到的最佳质量的图片数据
	file, err := os.Create(previewFilePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	_, err = file.Write(bestData)
	if err != nil {
		return "", err
	}

	return previewFileName, nil
}
