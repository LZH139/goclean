package previewer

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"goclean/config"
	"io"
	"strings"
)

// readOfficeFiles 从指定文件中读取前N行纯文本
func readOfficeFiles(filePath string, oType string) (string, error) {
	// 打开ZIP文件
	r, err := zip.OpenReader(filePath)
	if err != nil {
		return "", fmt.Errorf("打开文件失败: %v", err)
	}
	defer r.Close()

	switch oType {
	case "docx":
		return readDocxLines(&r.Reader, config.MaxTextLines)
	case "pptx":
		return readPptxLines(&r.Reader, config.MaxTextLines)
	case "xlsx":
		return readXlsxLines(&r.Reader, config.MaxTextLines)
	default:
		return "", fmt.Errorf("不支持的文件: %s", filePath)
	}
}

// readDocxLines 解析docx文件的前N行
func readDocxLines(r *zip.Reader, n int) (string, error) {
	var lines []string
	var builder strings.Builder

	// 查找word/document.xml
	for _, f := range r.File {
		if f.Name == "word/document.xml" {
			rc, err := f.Open()
			if err != nil {
				return "", fmt.Errorf("打开document.xml失败: %v", err)
			}
			defer rc.Close()

			// 流式解析XML
			decoder := xml.NewDecoder(rc)
			inParagraph := false
			inText := false
			for {
				token, err := decoder.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					return "", fmt.Errorf("解析XML失败: %v", err)
				}
				switch t := token.(type) {
				case xml.StartElement:
					if t.Name.Local == "p" {
						inParagraph = true
						builder.Reset()
					} else if t.Name.Local == "t" && inParagraph {
						inText = true
					}
				case xml.EndElement:
					if t.Name.Local == "p" && inParagraph {
						inParagraph = false
						if builder.Len() > 0 {
							line := strings.TrimSpace(builder.String())
							if line != "" {
								lines = append(lines, line)
								if len(lines) >= n {
									return strings.Join(lines, "\n"), nil
								}
							}
							builder.Reset()
						}
					} else if t.Name.Local == "t" {
						inText = false
					}
				case xml.CharData:
					if inText {
						builder.Write(t)
					}
				}
			}
			// 处理最后一个段落
			if builder.Len() > 0 && inParagraph {
				line := strings.TrimSpace(builder.String())
				if line != "" {
					lines = append(lines, line)
				}
			}
			break
		}
	}
	return strings.Join(lines, "\n"), nil
}

// readPptxLines 解析pptx文件的前N行
func readPptxLines(r *zip.Reader, n int) (string, error) {
	var lines []string
	var builder strings.Builder

	// 按顺序处理slideX.xml
	for i := 1; ; i++ {
		slideFile := fmt.Sprintf("ppt/slides/slide%d.xml", i)
		found := false
		for _, f := range r.File {
			if f.Name == slideFile {
				found = true
				rc, err := f.Open()
				if err != nil {
					return "", fmt.Errorf("打开%s失败: %v", slideFile, err)
				}
				defer rc.Close()

				// 流式解析XML
				decoder := xml.NewDecoder(rc)
				inParagraph := false
				inText := false
				for {
					token, err := decoder.Token()
					if err == io.EOF {
						break
					}
					if err != nil {
						return "", fmt.Errorf("解析%s失败: %v", slideFile, err)
					}
					switch t := token.(type) {
					case xml.StartElement:
						if t.Name.Local == "p" {
							inParagraph = true
							builder.Reset()
						} else if t.Name.Local == "t" && inParagraph {
							inText = true
						}
					case xml.EndElement:
						if t.Name.Local == "p" && inParagraph {
							inParagraph = false
							if builder.Len() > 0 {
								line := strings.TrimSpace(builder.String())
								if line != "" {
									lines = append(lines, line)
									if len(lines) >= n {
										return strings.Join(lines, "\n"), nil
									}
								}
								builder.Reset()
							}
						} else if t.Name.Local == "t" {
							inText = false
						}
					case xml.CharData:
						if inText {
							builder.Write(t)
						}
					}
				}
				// 处理最后一个段落
				if builder.Len() > 0 && inParagraph {
					line := strings.TrimSpace(builder.String())
					if line != "" {
						lines = append(lines, line)
					}
				}
				break
			}
		}
		if !found {
			break
		}
	}
	return strings.Join(lines, "\n"), nil
}

// readXlsxLines 解析xlsx文件的前N行
func readXlsxLines(r *zip.Reader, n int) (string, error) {
	var lines []string
	var builder strings.Builder

	// 查找xl/sharedStrings.xml
	for _, f := range r.File {
		if f.Name == "xl/sharedStrings.xml" {
			rc, err := f.Open()
			if err != nil {
				return "", fmt.Errorf("打开sharedStrings.xml失败: %v", err)
			}
			defer rc.Close()

			// 流式解析XML
			decoder := xml.NewDecoder(rc)
			inText := false
			for {
				token, err := decoder.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					return "", fmt.Errorf("解析XML失败: %v", err)
				}
				switch t := token.(type) {
				case xml.StartElement:
					if t.Name.Local == "t" {
						inText = true
						builder.Reset()
					}
				case xml.EndElement:
					if t.Name.Local == "t" {
						inText = false
						if builder.Len() > 0 {
							line := strings.TrimSpace(builder.String())
							if line != "" {
								lines = append(lines, line)
								if len(lines) >= n {
									return strings.Join(lines, "\n"), nil
								}
							}
							builder.Reset()
						}
					}
				case xml.CharData:
					if inText {
						builder.Write(t)
					}
				}
			}
			break
		}
	}
	return strings.Join(lines, "\n"), nil
}
