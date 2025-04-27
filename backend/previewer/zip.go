package previewer

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/nwaples/rardecode"
	"github.com/ulikunitz/xz"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// 限制参数
const (
	MaxEntries     = 500  // 最大条目数限制
	MaxDepth       = 10   // 最大深度限制
	MaxLineLength  = 256  // 单行最大长度
	InitialBufSize = 1024 // 初始缓冲区大小
)

// Node 表示文件树中的一个节点（文件或目录）
type Node struct {
	Name     string
	Children []*Node
}

// 内存池用于路径分割
var pathPool = sync.Pool{
	New: func() interface{} {
		return make([]string, 0, 16)
	},
}

// decodeFileName 尝试将文件名从GBK或UTF-8解码为UTF-8
func decodeFileName(name string) string {
	if utf8.ValidString(name) {
		return name
	}
	decoder := simplifiedchinese.GBK.NewDecoder()
	utf8Name, err := decoder.String(name)
	if err == nil && utf8.ValidString(utf8Name) {
		return utf8Name
	}
	return name
}

// getPathParts 从池中获取并分割路径
func getPathParts(path string) []string {
	parts := pathPool.Get().([]string)
	parts = parts[:0]
	for _, p := range strings.Split(filepath.ToSlash(path), "/") {
		if p != "" {
			parts = append(parts, decodeFileName(p))
		}
	}
	return parts
}

// putPathParts 将路径放回池中
func putPathParts(parts []string) {
	pathPool.Put(parts)
}

// addPath 向树中添加文件路径
func (n *Node) addPath(parts []string, entryCount *int, depth int) bool {
	if *entryCount >= MaxEntries || depth >= MaxDepth {
		return false
	}

	current := n
	for i, part := range parts {
		if depth+i >= MaxDepth {
			return false
		}

		var next *Node
		for _, child := range current.Children {
			if child.Name == part {
				next = child
				break
			}
		}

		if next == nil {
			if *entryCount >= MaxEntries {
				return false
			}
			next = &Node{Name: part}
			current.Children = append(current.Children, next)
			*entryCount++
		}
		current = next
	}
	return true
}

// formatTree 流式格式化树形结构
func (n *Node) formatTree(w io.Writer) error {
	type stackEntry struct {
		node     *Node
		prefix   string
		isLast   bool
		childIdx int
	}

	// 写入根节点
	if _, err := fmt.Fprintf(w, "%s\n", n.Name); err != nil {
		return err
	}

	if len(n.Children) == 0 {
		return nil
	}

	// 初始化栈
	stack := make([]stackEntry, 0, 32)
	stack = append(stack, stackEntry{
		node:     n,
		prefix:   "",
		isLast:   true,
		childIdx: 0,
	})

	for len(stack) > 0 {
		top := &stack[len(stack)-1]

		if top.childIdx < len(top.node.Children) {
			child := top.node.Children[top.childIdx]
			isChildLast := top.childIdx == len(top.node.Children)-1

			// 构建前缀
			newPrefix := top.prefix + "│   "
			if top.isLast {
				newPrefix = top.prefix + "    "
			}

			// 写入行
			connector := "├── "
			if isChildLast {
				connector = "└── "
			}
			if _, err := fmt.Fprintf(w, "%s%s%s\n", newPrefix, connector, child.Name); err != nil {
				return err
			}

			top.childIdx++

			// 如果有子节点则压栈
			if len(child.Children) > 0 {
				stack = append(stack, stackEntry{
					node:     child,
					prefix:   newPrefix,
					isLast:   isChildLast,
					childIdx: 0,
				})
			}
		} else {
			stack = stack[:len(stack)-1]
		}
	}
	return nil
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
		parts := getPathParts(f.Name)
		added := root.addPath(parts, &entryCount, 0)
		putPathParts(parts)

		if !added && entryCount >= MaxEntries {
			root.addPath([]string{"..."}, &entryCount, 0)
			break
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

		parts := getPathParts(header.Name)
		added := root.addPath(parts, &entryCount, 0)
		putPathParts(parts)

		if !added && entryCount >= MaxEntries {
			root.addPath([]string{"..."}, &entryCount, 0)
			break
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

		parts := getPathParts(header.Name)
		added := root.addPath(parts, &entryCount, 0)
		putPathParts(parts)

		if !added && entryCount >= MaxEntries {
			root.addPath([]string{"..."}, &entryCount, 0)
			break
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

		parts := getPathParts(header.Name)
		added := root.addPath(parts, &entryCount, 0)
		putPathParts(parts)

		if !added && entryCount >= MaxEntries {
			root.addPath([]string{"..."}, &entryCount, 0)
			break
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
		return "", fmt.Errorf("unsupported file: %s", filepath)
	}

	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	buf.Grow(InitialBufSize)
	if err := root.formatTree(&buf); err != nil {
		return "", err
	}
	return buf.String(), nil
}
