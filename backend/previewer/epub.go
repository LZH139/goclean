package previewer

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"goclean/config"
	"io"
	"path"
	"strings"

	"golang.org/x/net/html"
)

// ReadFirstNLines 从EPUB文件中读取前n行纯文本内容
func readEpub(filePath string) (string, error) {
	// 打开EPUB文件(ZIP格式)
	reader, err := zip.OpenReader(filePath)
	if err != nil {
		return "", err
	}
	defer reader.Close()

	// 查找container.xml以获取OPF文件路径
	var opfPath string
	for _, file := range reader.File {
		if file.Name == "META-INF/container.xml" {
			containerRC, err := file.Open()
			if err != nil {
				return "", err
			}

			buf := new(bytes.Buffer)
			_, err = io.Copy(buf, containerRC)
			containerRC.Close()
			if err != nil {
				return "", err
			}

			// 解析container.xml查找OPF文件路径
			opfPath, err = parseContainerXML(buf.Bytes())
			if err != nil {
				return "", err
			}
			break
		}
	}

	// 解析OPF文件获取内容文件顺序
	var contentFiles []string
	for _, file := range reader.File {
		if file.Name == opfPath {
			opfRC, err := file.Open()
			if err != nil {
				return "", err
			}

			buf := new(bytes.Buffer)
			_, err = io.Copy(buf, opfRC)
			opfRC.Close()
			if err != nil {
				return "", err
			}

			// 获取内容文件路径列表
			contentFiles, err = parseOPF(buf.Bytes(), path.Dir(opfPath))
			if err != nil {
				return "", err
			}
			break
		}
	}

	// 流式读取内容文件，提取纯文本，直到读取到n行
	var lines []string
	lineCount := 0

	for _, contentPath := range contentFiles {
		if lineCount >= config.MaxTextLines {
			break
		}

		// 查找内容文件
		for _, file := range reader.File {
			if file.Name == contentPath {
				rc, err := file.Open()
				if err != nil {
					return "", err
				}

				// 解析HTML文档
				doc, err := html.Parse(rc)
				rc.Close()
				if err != nil {
					return "", err
				}

				// 提取文本并按行拆分
				textLines := extractTextLines(doc)

				// 添加足够的行以达到n
				remainingLines := config.MaxTextLines - lineCount
				if len(textLines) <= remainingLines {
					lines = append(lines, textLines...)
					lineCount += len(textLines)
				} else {
					lines = append(lines, textLines[:remainingLines]...)
					lineCount = config.MaxTextLines
					break
				}
			}
		}
	}

	return strings.Join(lines, "\n"), nil
}

// parseContainerXML 解析container.xml获取OPF文件路径
func parseContainerXML(data []byte) (string, error) {
	type RootFile struct {
		FullPath string `xml:"full-path,attr"`
	}
	type RootFiles struct {
		RootFile RootFile `xml:"rootfile"`
	}
	type Container struct {
		RootFiles RootFiles `xml:"rootfiles"`
	}

	var container Container
	err := xml.Unmarshal(data, &container)
	if err != nil {
		return "", err
	}

	return container.RootFiles.RootFile.FullPath, nil
}

// parseOPF 解析OPF文件获取内容文件顺序
func parseOPF(data []byte, basePath string) ([]string, error) {
	type Item struct {
		ID        string `xml:"id,attr"`
		Href      string `xml:"href,attr"`
		MediaType string `xml:"media-type,attr"`
	}
	type Manifest struct {
		Items []Item `xml:"item"`
	}
	type ItemRef struct {
		IDRef string `xml:"idref,attr"`
	}
	type Spine struct {
		ItemRefs []ItemRef `xml:"itemref"`
	}
	type Package struct {
		Manifest Manifest `xml:"manifest"`
		Spine    Spine    `xml:"spine"`
	}

	var pkg Package
	err := xml.Unmarshal(data, &pkg)
	if err != nil {
		return nil, err
	}

	// 映射ID到文件路径
	idToPath := make(map[string]string)
	for _, item := range pkg.Manifest.Items {
		if strings.HasPrefix(item.MediaType, "application/xhtml+xml") ||
			strings.HasPrefix(item.MediaType, "text/html") {
			idToPath[item.ID] = path.Join(basePath, item.Href)
		}
	}

	// 按spine顺序返回内容文件路径
	var contentFiles []string
	for _, itemRef := range pkg.Spine.ItemRefs {
		if filePath, ok := idToPath[itemRef.IDRef]; ok {
			contentFiles = append(contentFiles, filePath)
		}
	}

	return contentFiles, nil
}

// extractTextLines 从HTML文档中提取纯文本并按行分割
func extractTextLines(n *html.Node) []string {
	var text string
	var extractText func(*html.Node)

	extractText = func(n *html.Node) {
		if n.Type == html.TextNode {
			text += strings.TrimSpace(n.Data) + " "
		}

		// 如果是段落、标题等元素，添加换行
		if n.Type == html.ElementNode &&
			(n.Data == "p" || n.Data == "h1" || n.Data == "h2" || n.Data == "h3" ||
				n.Data == "h4" || n.Data == "h5" || n.Data == "h6" ||
				n.Data == "div" || n.Data == "br" || n.Data == "li") {
			text += "\n"
		}

		// 不处理script和style标签中的内容
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style") {
			return
		}

		// 递归处理子节点
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			extractText(c)
		}
	}

	extractText(n)

	// 清理文本，移除多余的空白和空行
	lines := strings.Split(text, "\n")
	var result []string

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			result = append(result, line)
		}
	}

	return result
}
