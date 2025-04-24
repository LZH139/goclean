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
	"github.com/nwaples/rardecode"
	"github.com/tealeg/xlsx"
	"goclean/config"
	"goclean/models"
	"image"
	"image/jpeg"
	"io"
	"os"
	"os/exec"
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
func (fp *FilePreviewer) GeneratePreview(filePath string) (models.Preview, error) {
	mtype, err := mimetype.DetectFile(filePath)
	if err != nil {
		return models.Preview{}, fmt.Errorf("detect MIME type failed: %v", err)
	}

	switch {
	case mtype.Is("image/jpeg"),
		mtype.Is("image/png"),
		mtype.Is("image/gif"),
		mtype.Is("image/bmp"):
		img, err := fp.handleImage(filePath)
		if err != nil {
			return models.Preview{}, err
		}
		return fp.compressImageToByte(img)

	case mtype.Is("video/mp4") && !mtype.Is("audio/mp4"): // 明确排除音频
		img, err := fp.handleVideo(filePath)
		if err != nil {
			return models.Preview{}, err
		}
		return fp.compressImageToByte(img)

	case mtype.Is("video/x-msvideo"),
		mtype.Is("video/x-matroska"),
		mtype.Is("video/quicktime"):
		img, err := fp.handleVideo(filePath)
		if err != nil {
			return models.Preview{}, err
		}
		return fp.compressImageToByte(img)

	case mtype.Is("application/pdf"):
		img, err := fp.handlePDF(filePath)
		if err != nil {
			return models.Preview{}, err
		}
		return fp.compressImageToByte(img)

	case mtype.Is("application/epub+zip"):
		str, err := fp.handleEPUB(filePath)
		if err != nil {
			return models.Preview{}, err
		}
		return models.Preview{
			Type: "text",
			Data: []byte(str),
		}, nil

	case mtype.Is("application/vnd.openxmlformats-officedocument.wordprocessingml.document"):
		str, err := fp.handleDocx(filePath)
		if err != nil {
			return models.Preview{}, err
		}
		return models.Preview{
			Type: "text",
			Data: []byte(str),
		}, nil

	case mtype.Is("application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"):
		str, err := fp.handleXLSX(filePath)
		if err != nil {
			return models.Preview{}, err
		}
		return models.Preview{
			Type: "text",
			Data: []byte(str),
		}, nil

	case mtype.Is("application/vnd.openxmlformats-officedocument.presentationml.presentation"):
		str, err := fp.handlePPTX(filePath)
		if err != nil {
			return models.Preview{}, err
		}
		return models.Preview{
			Type: "text",
			Data: []byte(str),
		}, nil

	case strings.HasPrefix(mtype.String(), "text/"):
		str, err := fp.handlePlainText(filePath)
		if err != nil {
			return models.Preview{}, err
		}
		return models.Preview{
			Type: "text",
			Data: []byte(str),
		}, nil
	case mtype.Is("application/zip"):
		str, err := fp.handleZip(filePath)
		if err != nil {
			return models.Preview{}, err
		}
		return models.Preview{
			Type: "text",
			Data: []byte(str),
		}, nil

	case mtype.Is("application/x-rar-compressed"):
		str, err := fp.handleRar(filePath)
		if err != nil {
			return models.Preview{}, err
		}
		return models.Preview{
			Type: "text",
			Data: []byte(str),
		}, nil

	case mtype.Is("application/x-7z-compressed"):
		str, err := fp.handle7z(filePath)
		if err != nil {
			return models.Preview{}, err
		}
		return models.Preview{
			Type: "text",
			Data: []byte(str),
		}, nil

	case mtype.Is("application/gzip"):
		if strings.HasSuffix(strings.ToLower(filePath), ".tar.gz") ||
			strings.HasSuffix(strings.ToLower(filePath), ".tgz") {
			str, err := fp.handleTarGz(filePath)
			if err != nil {
				return models.Preview{}, err
			}
			return models.Preview{
				Type: "text",
				Data: []byte(str),
			}, nil
		}
		return models.Preview{}, nil

	default:
		return models.Preview{}, nil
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
		pic, err := fp.handleImage(filePath)
		if err != nil {
			return nil, err
		}
		return fp.compressImage(pic)
	case mtype.Is("video/mp4") && !mtype.Is("audio/mp4"): // 明确排除音频
		pic, err := fp.handleVideo(filePath)
		if err != nil {
			return nil, err
		}
		return fp.compressImage(pic)

	case mtype.Is("video/x-msvideo"),
		mtype.Is("video/x-matroska"),
		mtype.Is("video/quicktime"):
		pic, err := fp.handleVideo(filePath)
		if err != nil {
			return nil, err
		}
		return fp.compressImage(pic)
	case mtype.Is("application/pdf"):
		pic, err := fp.handlePDF(filePath)
		if err != nil {
			return nil, err
		}
		return fp.compressImage(pic)
	default:
		return nil, fmt.Errorf("unsupported file type: %s", mtype.String())
	}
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

	return compressedImg, nil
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
		current := root
		start := 0
		isLast := false

		for i, char := range path {
			if char == '/' || i == len(path)-1 {
				if i == len(path)-1 && char != '/' {
					i++
					isLast = true
				}
				if start < i {
					part := path[start:i]
					if part == "" {
						start = i + 1
						continue
					}
					isDir := f.FileInfo().IsDir() || !isLast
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
				start = i + 1
			}
		}
	}

	return fp.saveTree(root)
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
		current := root
		start := 0
		isLast := false

		for i, char := range path {
			if char == '/' || i == len(path)-1 {
				if i == len(path)-1 && char != '/' {
					i++
					isLast = true
				}
				if start < i {
					part := path[start:i]
					if part == "" {
						start = i + 1
						continue
					}
					isDir := hdr.IsDir || !isLast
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
				start = i + 1
			}
		}
	}

	return fp.saveTree(root)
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
		current := root
		start := 0
		isLast := false

		for i, char := range path {
			if char == '/' || i == len(path)-1 {
				if i == len(path)-1 && char != '/' {
					i++
					isLast = true
				}
				if start < i {
					part := path[start:i]
					if part == "" {
						start = i + 1
						continue
					}
					isDir := f.FileInfo().IsDir() || !isLast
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
				start = i + 1
			}
		}
	}

	return fp.saveTree(root)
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
		current := root
		start := 0
		isLast := false

		for i, char := range path {
			if char == '/' || i == len(path)-1 {
				if i == len(path)-1 && char != '/' {
					i++
					isLast = true
				}
				if start < i {
					part := path[start:i]
					if part == "" {
						start = i + 1
						continue
					}
					isDir := hdr.Typeflag == tar.TypeDir || !isLast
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
				start = i + 1
			}
		}
	}

	return fp.saveTree(root)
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

	keys := make([]string, 0, len(node.Children))
	for key := range node.Children {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for i, key := range keys {
		child := node.Children[key]
		isLastChild := i == len(keys)-1
		fp.buildTree(builder, child, prefix, isLastChild)
	}
}

func (fp *FilePreviewer) handlePlainText(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	var builder strings.Builder
	scanner := bufio.NewScanner(file)
	lineCount := 0
	for scanner.Scan() && lineCount < config.MaxTextLines {
		if lineCount > 0 {
			builder.WriteString("\n")
		}
		builder.WriteString(scanner.Text())
		lineCount++
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("scan error: %w", err)
	}
	return builder.String(), nil
}

func (fp *FilePreviewer) handlePPTX(filePath string) (string, error) {
	const (
		slidePathPrefix = "ppt/slides/slide"
		drawingMLNS     = "http://schemas.openxmlformats.org/drawingml/2006/main"
	)

	r, err := zip.OpenReader(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to open PPTX file: %w", err)
	}
	defer r.Close()

	var slides []*zip.File
	for _, f := range r.File {
		if strings.HasPrefix(f.Name, slidePathPrefix) && strings.HasSuffix(f.Name, ".xml") {
			slides = append(slides, f)
		}
	}

	var content strings.Builder
	lineCount := 0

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

			se, ok := token.(xml.StartElement)
			if !ok {
				continue
			}

			if se.Name.Space == drawingMLNS && se.Name.Local == "t" {
				var textElem struct {
					Text string `xml:",chardata"`
				}
				if err := decoder.DecodeElement(&textElem, &se); err != nil {
					rc.Close()
					return "", fmt.Errorf("failed to decode text element: %w", err)
				}

				if text := strings.TrimSpace(textElem.Text); text != "" {
					if lineCount > 0 {
						content.WriteString("\n")
					}
					content.WriteString(text)
					lineCount++
					if lineCount >= config.MaxTextLines {
						rc.Close()
						return content.String(), nil
					}
				}
			}
		}
		rc.Close()
	}

	return content.String(), nil
}

func (fp *FilePreviewer) handleEPUB(filePath string) (string, error) {
	reader := NewEPubReader()
	content, err := reader.ReadFirstNLines(filePath, config.MaxTextLines)
	if err != nil {
		return "", err
	}

	return content, nil
}

type Paragraph struct {
	XMLName  xml.Name `xml:"p"`
	TextRuns []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}

func (fp *FilePreviewer) handleDocx(filePath string) (string, error) {
	r, err := zip.OpenReader(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to open DOCX file: %w", err)
	}
	defer r.Close()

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

	rc, err := documentXML.Open()
	if err != nil {
		return "", fmt.Errorf("failed to open document.xml: %w", err)
	}
	defer rc.Close()

	var builder strings.Builder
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
				if paragraphCount > 0 {
					builder.WriteString("\n")
				}
				builder.WriteString(text)
				paragraphCount++
			}
		}
	}

	return builder.String(), nil
}

func (fp *FilePreviewer) handleXLSX(filePath string) (string, error) {
	xlFile, err := xlsx.OpenFile(filePath)
	if err != nil {
		return "", err
	}

	var content strings.Builder
	lineCount := 0

	for _, sheet := range xlFile.Sheets {
		for _, row := range sheet.Rows {
			firstCell := true
			for _, cell := range row.Cells {
				if !firstCell {
					content.WriteString("\t")
				}
				content.WriteString(cell.String())
				firstCell = false
			}
			content.WriteString("\n")
			lineCount++

			if lineCount >= config.MaxTextLines {
				return content.String(), nil
			}
		}
	}

	return content.String(), nil
}

func (fp *FilePreviewer) handleImage(filePath string) (image.Image, error) {
	img, err := imaging.Open(filePath)
	if err != nil {
		return nil, err
	}

	return img, nil
}

func (fp *FilePreviewer) handleVideo(filePath string) (image.Image, error) {
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return nil, fmt.Errorf("file does not exist: %s", filePath)
	}

	cmd := exec.Command("ffmpeg",
		"-i", filePath,
		"-ss", "50%",
		"-vframes", "1",
		"-f", "image2pipe",
		"-c:v", "mjpeg",
		"-pix_fmt", "yuvj420p",
		"-color_range", "jpeg",
		"-loglevel", "error",
		"-",
	)

	stdoutReader, stdoutWriter := io.Pipe()
	stderr := new(bytes.Buffer)
	cmd.Stdout = stdoutWriter
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("ffmpeg start error: %w", err)
	}

	var img image.Image
	var decodeErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		img, _, decodeErr = image.Decode(stdoutReader)
		if decodeErr != nil {
			decodeErr = fmt.Errorf("image decode error: %w", decodeErr)
		}
	}()

	if err := cmd.Wait(); err != nil {
		stdoutWriter.Close()
		<-done
		return nil, fmt.Errorf("ffmpeg error: %s, %w", stderr.String(), err)
	}
	stdoutWriter.Close()

	<-done
	if decodeErr != nil {
		return nil, decodeErr
	}

	return img, nil
}

// handlePDF 提取 PDF 第一页作为缩略图
func (fp *FilePreviewer) handlePDF(filePath string) (image.Image, error) {
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return nil, fmt.Errorf("file does not exist: %s", filePath)
	}

	cmd := exec.Command("pdftoppm",
		"-f", "1",
		"-l", "1",
		"-jpeg",
		"-scale-to", "128",
		"-singlefile",
		filePath,
		"-",
	)

	stdoutReader, stdoutWriter := io.Pipe()
	stderr := new(bytes.Buffer)
	cmd.Stdout = stdoutWriter
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("pdftoppm start error: %w", err)
	}

	var img image.Image
	var decodeErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		img, _, decodeErr = image.Decode(stdoutReader)
		if decodeErr != nil {
			decodeErr = fmt.Errorf("image decode error: %w", decodeErr)
		}
	}()

	if err := cmd.Wait(); err != nil {
		stdoutWriter.Close()
		<-done
		return nil, fmt.Errorf("pdftoppm error: %s, %w", stderr.String(), err)
	}
	stdoutWriter.Close()

	<-done
	if decodeErr != nil {
		return nil, decodeErr
	}

	return img, nil
}

func (fp *FilePreviewer) compressImageToByte(img image.Image) (models.Preview, error) {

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

	var buf bytes.Buffer
	// 将图像编码为 JPEG 格式
	err := jpeg.Encode(&buf, compressedImg, &jpeg.Options{Quality: config.JPEGQuality})
	if err != nil {
		return models.Preview{}, err
	}

	return models.Preview{
		Type: "image",
		Data: buf.Bytes(),
	}, nil
}

func (fp *FilePreviewer) saveTree(root *TreeNode) (string, error) {
	var builder strings.Builder
	fp.buildTree(&builder, root, "", true)
	return strings.TrimSpace(builder.String()), nil
}
