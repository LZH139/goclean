package previewer

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"goclean/config"
	"io"
	"strconv"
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

// readDocxLines 解析docx文件的前N行（保留原代码）
func readDocxLines(r *zip.Reader, n int) (string, error) {
	lines := make([]string, 0, n)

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
			decoder.Strict = false
			var builder strings.Builder
			inParagraph := false
			inText := false

			for len(lines) < n {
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

// readPptxLines 解析pptx文件的前N行（保留原代码）
func readPptxLines(r *zip.Reader, n int) (string, error) {
	lines := make([]string, 0, n)

	// 按顺序处理slideX.xml
	for i := 1; len(lines) < n; i++ {
		slideFile := fmt.Sprintf("ppt/slides/slide%d.xml", i)
		found := false
		for _, f := range r.File {
			if f.Name == slideFile {
				found = true
				rc, err := f.Open()
				if err != nil {
					return "", fmt.Errorf("打开%s失败: %v", slideFile, err)
				}

				// 流式解析XML
				decoder := xml.NewDecoder(rc)
				decoder.Strict = false
				var builder strings.Builder
				inParagraph := false
				inText := false

				for len(lines) < n {
					token, err := decoder.Token()
					if err == io.EOF {
						break
					}
					if err != nil {
						rc.Close()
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
										rc.Close()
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
				rc.Close()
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
	// 首先解析 sharedStrings.xml，构建字符串索引表
	sharedStrings, err := parseSharedStrings(r)
	if err != nil {
		return "", fmt.Errorf("解析sharedStrings.xml失败: %v", err)
	}

	// 解析工作表（默认使用 sheet1.xml）
	var lines []string
	for _, f := range r.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, err := f.Open()
			if err != nil {
				return "", fmt.Errorf("打开sheet1.xml失败: %v", err)
			}
			defer rc.Close()

			// 流式解析XML
			decoder := xml.NewDecoder(rc)
			decoder.Strict = false
			var rowCells []string
			inRow := false
			inCell := false
			inValue := false
			var cellType string
			var cellValue string

			for len(lines) < n {
				token, err := decoder.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					return "", fmt.Errorf("解析sheet1.xml失败: %v", err)
				}

				switch t := token.(type) {
				case xml.StartElement:
					switch t.Name.Local {
					case "row":
						inRow = true
						rowCells = rowCells[:0] // 清空当前行
					case "c":
						inCell = true
						cellType = ""
						for _, attr := range t.Attr {
							if attr.Name.Local == "t" {
								cellType = attr.Value // 检查是否为 sharedString
							}
						}
					case "v":
						if inCell {
							inValue = true
							cellValue = ""
						}
					}
				case xml.EndElement:
					switch t.Name.Local {
					case "row":
						if inRow && len(rowCells) > 0 {
							lines = append(lines, strings.Join(rowCells, ","))
							if len(lines) >= n {
								return strings.Join(lines, "\n"), nil
							}
						}
						inRow = false
					case "c":
						inCell = false
					case "v":
						if inValue && inCell {
							if cellType == "s" && cellValue != "" {
								// 转换为 sharedStrings 索引
								if idx, err := strconv.Atoi(cellValue); err == nil && idx < len(sharedStrings) {
									rowCells = append(rowCells, strings.TrimSpace(sharedStrings[idx]))
								}
							} else {
								// 直接使用单元格值（数字或其他类型）
								rowCells = append(rowCells, strings.TrimSpace(cellValue))
							}
						}
						inValue = false
					}
				case xml.CharData:
					if inValue {
						cellValue += string(t)
					}
				}
			}

			// 处理最后一行
			if inRow && len(rowCells) > 0 {
				lines = append(lines, strings.Join(rowCells, ","))
			}
			break
		}
	}

	return strings.Join(lines, "\n"), nil
}

// parseSharedStrings 解析 sharedStrings.xml，构建字符串索引表
func parseSharedStrings(r *zip.Reader) ([]string, error) {
	for _, f := range r.File {
		if f.Name == "xl/sharedStrings.xml" {
			rc, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("打开sharedStrings.xml失败: %v", err)
			}
			defer rc.Close()

			// 流式解析XML
			decoder := xml.NewDecoder(rc)
			decoder.Strict = false
			var sharedStrings []string
			var builder strings.Builder
			inText := false

			for {
				token, err := decoder.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					return nil, fmt.Errorf("解析sharedStrings.xml失败: %v", err)
				}

				switch t := token.(type) {
				case xml.StartElement:
					if t.Name.Local == "t" {
						inText = true
						builder.Reset()
					}
				case xml.EndElement:
					if t.Name.Local == "t" && inText {
						inText = false
						if builder.Len() > 0 {
							sharedStrings = append(sharedStrings, builder.String())
						}
					}
				case xml.CharData:
					if inText {
						builder.Write(t)
					}
				}
			}

			return sharedStrings, nil
		}
	}
	return nil, nil
}
