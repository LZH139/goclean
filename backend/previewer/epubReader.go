package previewer

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"golang.org/x/net/html"
	"io"
	"path/filepath"
	"strings"
)

// EPubReader 封装EPUB读取功能
type EPubReader struct{}

// NewEPubRead 创建新的EPUB阅读器实例
func NewEPubReader() *EPubReader {
	return &EPubReader{}
}

// ReadFirstNLines 读取EPUB文件的前N行文本
func (r *EPubReader) ReadFirstNLines(epubPath string, n int) (string, error) {
	if n <= 0 {
		return "", errors.New("line count must be positive")
	}

	// 打开EPUB文件
	zr, err := zip.OpenReader(epubPath)
	if err != nil {
		return "", err
	}
	defer zr.Close()

	// 解析container.xml获取OPF路径
	opfPath, err := r.findOPFPath(&zr.Reader)
	if err != nil {
		return "", err
	}

	// 解析OPF文件
	opf, basePath, err := r.parseOPF(&zr.Reader, opfPath)
	if err != nil {
		return "", err
	}

	// 收集文本内容
	var result strings.Builder
	linesCollected := 0

	// 遍历spine中的项目
	for _, itemRef := range opf.Spine.ItemRefs {
		if linesCollected >= n {
			break
		}

		// 查找对应的manifest项
		for _, item := range opf.Manifest.Items {
			if item.Id == itemRef.IdRef && strings.HasPrefix(item.MediaType, "application/xhtml+xml") {
				contentPath := filepath.Join(basePath, item.Href)
				text, err := r.extractTextFromFile(&zr.Reader, contentPath)
				if err != nil {
					return "", err
				}

				// 按行处理文本
				lines := strings.Split(text, "\n")
				for _, line := range lines {
					if strings.TrimSpace(line) != "" {
						result.WriteString(line + "\n")
						linesCollected++
						if linesCollected >= n {
							break
						}
					}
				}
				break
			}
		}
	}

	return strings.TrimSpace(result.String()), nil
}

func (r *EPubReader) findOPFPath(z *zip.Reader) (string, error) {
	for _, f := range z.File {
		if f.Name == "META-INF/container.xml" {
			rc, err := f.Open()
			if err != nil {
				return "", err
			}
			defer rc.Close()

			var container struct {
				Rootfiles []struct {
					FullPath string `xml:"full-path,attr"`
				} `xml:"rootfiles>rootfile"`
			}

			if err := xml.NewDecoder(rc).Decode(&container); err != nil {
				return "", err
			}

			if len(container.Rootfiles) > 0 {
				return container.Rootfiles[0].FullPath, nil
			}
		}
	}
	return "", errors.New("OPF path not found")
}

func (r *EPubReader) parseOPF(z *zip.Reader, opfPath string) (*struct {
	Manifest struct {
		Items []struct {
			Id        string `xml:"id,attr"`
			Href      string `xml:"href,attr"`
			MediaType string `xml:"media-type,attr"`
		} `xml:"item"`
	} `xml:"manifest"`
	Spine struct {
		ItemRefs []struct {
			IdRef string `xml:"idref,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}, string, error) {
	for _, f := range z.File {
		if f.Name == opfPath {
			rc, err := f.Open()
			if err != nil {
				return nil, "", err
			}
			defer rc.Close()

			var opf struct {
				Manifest struct {
					Items []struct {
						Id        string `xml:"id,attr"`
						Href      string `xml:"href,attr"`
						MediaType string `xml:"media-type,attr"`
					} `xml:"item"`
				} `xml:"manifest"`
				Spine struct {
					ItemRefs []struct {
						IdRef string `xml:"idref,attr"`
					} `xml:"itemref"`
				} `xml:"spine"`
			}

			if err := xml.NewDecoder(rc).Decode(&opf); err != nil {
				return nil, "", err
			}

			basePath := filepath.Dir(opfPath)
			return &opf, basePath, nil
		}
	}
	return nil, "", errors.New("OPF file not found")
}

func (r *EPubReader) extractTextFromFile(z *zip.Reader, path string) (string, error) {
	for _, f := range z.File {
		if f.Name == path {
			rc, err := f.Open()
			if err != nil {
				return "", err
			}
			defer rc.Close()

			return r.extractText(rc)
		}
	}
	return "", errors.New("file not found: " + path)
}

func (r *EPubReader) extractText(reader io.Reader) (string, error) {
	doc, err := html.Parse(reader)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	var f func(*html.Node)
	f = func(n *html.Node) {
		if n.Type == html.TextNode {
			buf.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			f(c)
		}
	}
	f(doc)

	// 清理文本格式
	text := strings.Join(strings.Fields(buf.String()), " ")
	return text, nil
}
