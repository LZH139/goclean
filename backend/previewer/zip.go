package previewer

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/nwaples/rardecode"
	"github.com/ulikunitz/xz"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// 最大条目数和最大深度限制
const (
	MaxEntries = 10000 // 最大条目数限制
	MaxDepth   = 100   // 最大深度限制
)

// Node 表示文件树中的一个节点（文件或目录）
type Node struct {
	Name     string
	Children []*Node
}

// decodeFileName 尝试将文件名从GBK或UTF-8解码为UTF-8
func decodeFileName(name string) string {
	// 检查是否为有效UTF-8
	if utf8.ValidString(name) {
		return name
	}
	// 尝试将GBK转换为UTF-8
	decoder := simplifiedchinese.GBK.NewDecoder()
	utf8Name, err := decoder.String(name)
	if err == nil && utf8.ValidString(utf8Name) {
		return utf8Name
	}
	// 如果GBK解码失败，返回原始名称（避免丢失信息）
	return name
}

// addPath 向树中添加文件路径
func (n *Node) addPath(path string, entryCount *int, depth int) bool {
	// 检查最大条目数限制
	if *entryCount >= MaxEntries {
		return false
	}

	// 检查最大深度限制
	if depth >= MaxDepth {
		return false
	}

	// 解码路径中的每个部分
	parts := strings.Split(filepath.ToSlash(path), "/")
	current := n
	for i, part := range parts {
		if part == "" {
			continue
		}
		// 检查当前深度
		currentDepth := depth + i
		if currentDepth >= MaxDepth {
			return false
		}

		// 解码文件名
		part = decodeFileName(part)
		// 查找是否已有子节点
		var next *Node
		for _, child := range current.Children {
			if child.Name == part {
				next = child
				break
			}
		}
		// 如果没有，创建新节点
		if next == nil {
			next = &Node{Name: part}
			current.Children = append(current.Children, next)
			*entryCount++
		}
		current = next
	}
	return true
}

// formatTree 将树形结构格式化为字符串
func (n *Node) formatTree(prefix string, isLast bool) string {
	var builder strings.Builder

	// 写入当前节点
	connector := "├── "
	if isLast {
		connector = "└── "
	}
	builder.WriteString(prefix)
	builder.WriteString(connector)
	builder.WriteString(n.Name)
	builder.WriteString("\n")

	// 按名称排序子节点
	sort.Slice(n.Children, func(i, j int) bool {
		return n.Children[i].Name < n.Children[j].Name
	})

	// 递归格式化子节点
	newPrefix := prefix + "│   "
	if isLast {
		newPrefix = prefix + "    "
	}
	for i, child := range n.Children {
		builder.WriteString(child.formatTree(newPrefix, i == len(n.Children)-1))
	}

	return builder.String()
}

// readZipDir 读取ZIP文件的目录
func readZipDir(file *os.File) (*Node, error) {
	fileInfo, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat file: %w", err)
	}
	reader, err := zip.NewReader(file, fileInfo.Size())
	if err != nil {
		return nil, fmt.Errorf("open zip: %w", err)
	}

	root := &Node{Name: filepath.Base(file.Name())}
	entryCount := 0
	for _, f := range reader.File {
		if !root.addPath(f.Name, &entryCount, 0) {
			// 如果达到限制，添加一个提示节点
			if entryCount >= MaxEntries {
				root.addPath("... (达到最大条目数限制)", &entryCount, 0)
				break
			}
		}
	}
	return root, nil
}

// readRarDir 读取RAR文件的目录
func readRarDir(file *os.File) (*Node, error) {
	reader, err := rardecode.NewReader(file, "")
	if err != nil {
		return nil, fmt.Errorf("open rar: %w", err)
	}

	root := &Node{Name: filepath.Base(file.Name())}
	entryCount := 0
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read rar entry: %w", err)
		}
		if !root.addPath(header.Name, &entryCount, 0) {
			// 如果达到限制，添加一个提示节点
			if entryCount >= MaxEntries {
				root.addPath("... (达到最大条目数限制)", &entryCount, 0)
				break
			}
		}
	}
	return root, nil
}

// read7zDir 读取7z文件的目录
func read7zDir(file *os.File) (*Node, error) {
	reader, err := xz.NewReader(file)
	if err != nil {
		return nil, fmt.Errorf("open 7z: %w", err)
	}

	// 假设7z内容是tar格式（常见做法）
	tarReader := tar.NewReader(reader)
	root := &Node{Name: filepath.Base(file.Name())}
	entryCount := 0
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read 7z tar entry: %w", err)
		}
		if !root.addPath(header.Name, &entryCount, 0) {
			// 如果达到限制，添加一个提示节点
			if entryCount >= MaxEntries {
				root.addPath("... (达到最大条目数限制)", &entryCount, 0)
				break
			}
		}
	}
	return root, nil
}

// readTarGzDir 读取tar.gz文件的目录
func readTarGzDir(file *os.File) (*Node, error) {
	gzReader, err := gzip.NewReader(file)
	if err != nil {
		return nil, fmt.Errorf("open gzip: %w", err)
	}
	defer gzReader.Close()

	tarReader := tar.NewReader(gzReader)
	root := &Node{Name: filepath.Base(file.Name())}
	entryCount := 0
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read tar entry: %w", err)
		}
		if !root.addPath(header.Name, &entryCount, 0) {
			// 如果达到限制，添加一个提示节点
			if entryCount >= MaxEntries {
				root.addPath("... (达到最大条目数限制)", &entryCount, 0)
				break
			}
		}
	}
	return root, nil
}

// readCompressedDir 读取压缩文件的目录并返回树形结构字符串
func readCompressedDir(filepath string, zType string) (string, error) {
	file, err := os.Open(filepath)
	if err != nil {
		return "", fmt.Errorf("open file: %w", err)
	}
	defer file.Close()

	// 根据文件扩展名选择解压方式
	var root *Node
	switch zType {
	case "zip":
		root, err = readZipDir(file)
	case "rar":
		root, err = readRarDir(file)
	case "7z":
		root, err = read7zDir(file)
	case "gz", "tgz":
		root, err = readTarGzDir(file)
	default:
		err = fmt.Errorf("unsupported file: %s", filepath)
	}

	if err != nil {
		return "", err
	}

	// 构建树形结构字符串
	var builder strings.Builder
	builder.WriteString(root.Name)
	builder.WriteString("\n")
	builder.WriteString(root.formatTree("", true))
	return builder.String(), nil
}
