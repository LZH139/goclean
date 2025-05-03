package utils

import (
	"errors"
	"github.com/google/uuid"
	"goclean/log"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/cespare/xxhash"
	"github.com/gabriel-vasile/mimetype"
)

// FileType represents a file type with associated methods to check its category.
type FileType struct {
	Type string // File type (e.g., "jpg", "mp4", "txt", "unknown")
}

// IsImage returns true if the file type is an image.
func (ft FileType) IsImage() bool {
	imageTypes := map[string]bool{
		"png":  true,
		"apng": true,
		"jpg":  true,
		"jxl":  true,
		"jp2":  true,
		"jpf":  true,
		"jpm":  true,
		"jxs":  true,
		"gif":  true,
		"webp": true,
		"tiff": true,
		"bmp":  true,
		"ico":  true,
		"avif": true,
		"heic": true,
		"heif": true,
		"bpg":  true,
		"djvu": true,
		"hdr":  true,
		"icns": true,
		"jxr":  true,
		"psd":  true,
		"svg":  true,
		"xcf":  true,
		"pat":  true,
		"gbr":  true,
	}
	return imageTypes[ft.Type]
}

// IsVideo returns true if the file type is a video.
func (ft FileType) IsVideo() bool {
	videoTypes := map[string]bool{
		"mpeg": true,
		"mov":  true,
		"mp4":  true,
		"3gp":  true,
		"3g2":  true,
		"m4v":  true,
		"mj2":  true,
		"dvb":  true,
		"webm": true,
		"avi":  true,
		"flv":  true,
		"mkv":  true,
		"asf":  true,
		"ogv":  true,
		"rmvb": true,
	}
	return videoTypes[ft.Type]
}

// IsText returns true if the file type is a text-based file.
func (ft FileType) IsText() bool {
	textTypes := map[string]bool{
		"txt":     true,
		"html":    true,
		"xml":     true,
		"rss":     true,
		"atom":    true,
		"x3d":     true,
		"kml":     true,
		"xlf":     true,
		"dae":     true,
		"gml":     true,
		"gpx":     true,
		"tcx":     true,
		"amf":     true,
		"3mf":     true,
		"xfdf":    true,
		"owl":     true,
		"php":     true,
		"js":      true,
		"lua":     true,
		"pl":      true,
		"py":      true,
		"json":    true,
		"geojson": true,
		"ndjson":  true,
		"rtf":     true,
		"srt":     true,
		"tcl":     true,
		"csv":     true,
		"tsv":     true,
		"vcf":     true,
		"ics":     true,
		"warc":    true,
		"vtt":     true,
	}
	return textTypes[ft.Type]
}

// String returns the file type as a string.
func (ft FileType) String() string {
	return ft.Type
}

// GetFileType returns the file type as a string (e.g., "mp4", "pdf") based on MIME type or extension.
// If the MIME type is not recognized or file has no extension, returns "unknown".
func GetFileType(filePath string) FileType {
	// Detect MIME type using mimetype library
	mimetype.SetLimit(1024 * 1024)
	// Map MIME types to file types
	mimeToType := map[string]string{
		"application/octet-stream":    "binary",
		"image/x-xpixmap":             "xpm",
		"application/x-7z-compressed": "7z",
		"application/zip":             "zip",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":         "xlsx",
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document":   "docx",
		"application/vnd.openxmlformats-officedocument.presentationml.presentation": "pptx",
		"application/epub+zip":                                     "epub",
		"application/vnd.android.package-archive":                  "apk",
		"application/jar":                                          "jar",
		"application/vnd.oasis.opendocument.text":                  "odt",
		"application/vnd.oasis.opendocument.text-template":         "ott",
		"application/vnd.oasis.opendocument.spreadsheet":           "ods",
		"application/vnd.oasis.opendocument.spreadsheet-template":  "ots",
		"application/vnd.oasis.opendocument.presentation":          "odp",
		"application/vnd.oasis.opendocument.presentation-template": "otp",
		"application/vnd.oasis.opendocument.graphics":              "odg",
		"application/vnd.oasis.opendocument.graphics-template":     "otg",
		"application/vnd.oasis.opendocument.formula":               "odf",
		"application/vnd.oasis.opendocument.chart":                 "odc",
		"application/vnd.sun.xml.calc":                             "sxc",
		"application/pdf":                                          "pdf",
		"application/vnd.fdf":                                      "fdf",
		"application/x-ole-storage":                                "ole",
		"application/x-ms-installer":                               "msi",
		"application/vnd.ms-outlook":                               "msg",
		"application/vnd.ms-excel":                                 "xls",
		"application/vnd.ms-publisher":                             "pub",
		"application/vnd.ms-powerpoint":                            "ppt",
		"application/msword":                                       "doc",
		"application/postscript":                                   "ps",
		"image/vnd.adobe.photoshop":                                "psd",
		"application/pkcs7-signature":                              "p7s",
		"application/ogg":                                          "ogg",
		"audio/ogg":                                                "oga",
		"video/ogg":                                                "ogv",
		"image/png":                                                "png",
		"image/vnd.mozilla.apng":                                   "apng",
		"image/jpeg":                                               "jpg",
		"image/jxl":                                                "jxl",
		"image/jp2":                                                "jp2",
		"image/jpx":                                                "jpf",
		"image/jpm":                                                "jpm",
		"image/jxs":                                                "jxs",
		"image/gif":                                                "gif",
		"image/webp":                                               "webp",
		"application/vnd.microsoft.portable-executable":            "exe",
		"application/x-elf":                                        "elf",
		"application/x-object":                                     "object",
		"application/x-executable":                                 "executable",
		"application/x-sharedlib":                                  "so",
		"application/x-coredump":                                   "coredump",
		"application/x-archive":                                    "archive",
		"application/vnd.debian.binary-package":                    "deb",
		"application/x-tar":                                        "tar",
		"application/x-xar":                                        "xar",
		"application/x-bzip2":                                      "bz2",
		"application/fits":                                         "fits",
		"image/tiff":                                               "tiff",
		"image/bmp":                                                "bmp",
		"image/x-icon":                                             "ico",
		"audio/mpeg":                                               "mp3",
		"audio/flac":                                               "flac",
		"audio/midi":                                               "midi",
		"audio/ape":                                                "ape",
		"audio/musepack":                                           "mpc",
		"audio/amr":                                                "amr",
		"audio/wav":                                                "wav",
		"audio/aiff":                                               "aiff",
		"audio/basic":                                              "au",
		"video/mpeg":                                               "mpeg",
		"video/quicktime":                                          "mov",
		"video/mp4":                                                "mp4",
		"image/avif":                                               "avif",
		"video/3gpp":                                               "3gp",
		"video/3gpp2":                                              "3g2",
		"audio/mp4":                                                "m4a",
		"video/x-m4v":                                              "m4v",
		"image/heic":                                               "heic",
		"image/heif":                                               "heif",
		"video/mj2":                                                "mj2",
		"video/vnd.dvb.file":                                       "dvb",
		"video/webm":                                               "webm",
		"video/x-msvideo":                                          "avi",
		"video/x-flv":                                              "flv",
		"video/x-matroska":                                         "mkv",
		"video/x-ms-asf":                                           "asf",
		"audio/aac":                                                "aac",
		"audio/x-unknown":                                          "voc",
		"application/vnd.apple.mpegurl":                            "m3u",
		"application/vnd.rn-realmedia-vbr":                         "rmvb",
		"application/gzip":                                         "gz",
		"application/x-java-applet":                                "class",
		"application/x-shockwave-flash":                            "swf",
		"application/x-chrome-extension":                           "crx",
		"font/ttf":                                                 "ttf",
		"font/woff":                                                "woff",
		"font/woff2":                                               "woff2",
		"font/otf":                                                 "otf",
		"font/collection":                                          "ttc",
		"application/vnd.ms-fontobject":                            "eot",
		"application/wasm":                                         "wasm",
		"application/vnd.shx":                                      "shx",
		"application/vnd.shp":                                      "shp",
		"application/x-dbf":                                        "dbf",
		"application/dicom":                                        "dcm",
		"application/x-rar-compressed":                             "rar",
		"image/vnd.djvu":                                           "djvu",
		"application/x-mobipocket-ebook":                           "mobi",
		"application/x-ms-reader":                                  "lit",
		"image/bpg":                                                "bpg",
		"application/cbor":                                         "cbor",
		"application/vnd.sqlite3":                                  "sqlite",
		"image/vnd.dwg":                                            "dwg",
		"application/vnd.nintendo.snes.rom":                        "nes",
		"application/x-ms-shortcut":                                "lnk",
		"application/x-mach-binary":                                "macho",
		"audio/qcelp":                                              "qcp",
		"image/x-icns":                                             "icns",
		"image/vnd.radiance":                                       "hdr",
		"application/marc":                                         "mrc",
		"application/x-msaccess":                                   "mdb",
		"application/zstd":                                         "zst",
		"application/vnd.ms-cab-compressed":                        "cab",
		"application/x-rpm":                                        "rpm",
		"application/x-xz":                                         "xz",
		"application/lzip":                                         "lz",
		"application/x-bittorrent":                                 "torrent",
		"application/x-cpio":                                       "cpio",
		"application/tzif":                                         "tzif",
		"image/x-xcf":                                              "xcf",
		"image/x-gimp-pat":                                         "pat",
		"image/x-gimp-gbr":                                         "gbr",
		"model/gltf-binary":                                        "glb",
		"image/jxr":                                                "jxr",
		"application/vnd.apache.parquet":                           "parquet",
		"text/plain":                                               "txt",
		"text/html":                                                "html",
		"image/svg+xml":                                            "svg",
		"text/xml":                                                 "xml",
		"application/rss+xml":                                      "rss",
		"application/atom+xml":                                     "atom",
		"model/x3d+xml":                                            "x3d",
		"application/vnd.google-earth.kml+xml":                     "kml",
		"application/x-xliff+xml":                                  "xlf",
		"model/vnd.collada+xml":                                    "dae",
		"application/gml+xml":                                      "gml",
		"application/gpx+xml":                                      "gpx",
		"application/vnd.garmin.tcx+xml":                           "tcx",
		"application/x-amf":                                        "amf",
		"application/vnd.ms-package.3dmanufacturing-3dmodel+xml": "3mf",
		"application/vnd.adobe.xfdf":                             "xfdf",
		"application/owl+xml":                                    "owl",
		"text/x-php":                                             "php",
		"text/javascript":                                        "js",
		"text/x-lua":                                             "lua",
		"text/x-perl":                                            "pl",
		"text/x-python":                                          "py",
		"application/json":                                       "json",
		"application/geo+json":                                   "geojson",
		"application/x-ndjson":                                   "ndjson",
		"text/rtf":                                               "rtf",
		"application/x-subrip":                                   "srt",
		"text/x-tcl":                                             "tcl",
		"text/csv":                                               "csv",
		"text/tab-separated-values":                              "tsv",
		"text/vcard":                                             "vcf",
		"text/calendar":                                          "ics",
		"application/warc":                                       "warc",
		"text/vtt":                                               "vtt",
	}

	var mimeStr string
	mime, err := mimetype.DetectFile(filePath)
	if err != nil {
		goto otherDetecter
	}
	// Get the MIME type string
	mimeStr = mime.String()
	if fileType, exists := mimeToType[mimeStr]; exists {
		return FileType{Type: fileType}
	}
otherDetecter:
	fileType, err := getTypeByReading(filePath)
	if err != nil {
		return FileType{Type: getTypeFromExtension(filePath)}
	}
	return FileType{Type: fileType}
}

// getTypeFromExtension extracts the file extension and returns it as the file type.
// If no extension is found, returns "unknown".
func getTypeFromExtension(filePath string) string {
	ext := strings.TrimPrefix(filepath.Ext(filePath), ".")
	if ext == "" {
		return "unknown"
	}
	return strings.ToLower(ext)
}

func getTypeByReading(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	// 读取文件前512字节用于检测
	buffer := make([]byte, 512)
	n, err := file.Read(buffer)
	if err != nil && err != io.EOF {
		return "", err
	}
	buffer = buffer[:n]

	if isTextContent(buffer) {
		return "txt", nil
	}
	return "", errors.New("unknown file type")
}

func FastCalculateFileHash(filePath string) (uint64, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	// Get file size to determine read positions
	fileInfo, err := file.Stat()
	if err != nil {
		return 0, err
	}
	fileSize := fileInfo.Size()

	const chunkSize = 64 * 1024 // 64KB
	hash := xxhash.New()

	// Read first 64KB
	firstChunk := make([]byte, chunkSize)
	n, err := file.Read(firstChunk)
	if err != nil && err != io.EOF {
		return 0, err
	}
	hash.Write(firstChunk[:n])

	// For files larger than 128KB, read middle 64KB
	if fileSize > 2*chunkSize {
		middlePos := fileSize/2 - chunkSize/2
		_, err = file.Seek(middlePos, io.SeekStart)
		if err != nil {
			return 0, err
		}

		middleChunk := make([]byte, chunkSize)
		n, err = file.Read(middleChunk)
		if err != nil && err != io.EOF {
			return 0, err
		}
		hash.Write(middleChunk[:n])
	}

	// For files larger than 64KB, read last 64KB
	if fileSize > chunkSize {
		_, err = file.Seek(-chunkSize, io.SeekEnd)
		if err != nil {
			return 0, err
		}

		lastChunk := make([]byte, chunkSize)
		n, err = file.Read(lastChunk)
		if err != nil && err != io.EOF {
			return 0, err
		}
		hash.Write(lastChunk[:n])
	}

	return hash.Sum64(), nil
}

// CalculateFileHash computes MD5 hash of a file
func CalculateFileHash(filePath string) (uint64, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	hash := xxhash.New()
	const bufferSize = 3 * 1024 * 1024 // buffer
	buffer := make([]byte, bufferSize)

	for {
		n, err := file.Read(buffer)
		if err != nil && err != io.EOF {
			return 0, err
		}
		if n == 0 {
			break
		}
		hash.Write(buffer[:n])
	}

	return hash.Sum64(), nil
}

func PathToUUID(path string) uuid.UUID {
	// 标准化路径：清理并统一使用正斜杠
	cleanedPath := filepath.ToSlash(filepath.Clean(path))

	// 使用预定义的命名空间（例如NameSpaceURL）或自定义的命名空间
	ns := uuid.NameSpaceURL // 或 customNamespace

	// 生成UUID版本5（基于SHA-1）
	return uuid.NewSHA1(ns, []byte(cleanedPath))
}

// isTextContent 通过内容判断是否为文本
func isTextContent(data []byte) bool {
	// 空文件视为文本
	if len(data) == 0 {
		return true
	}

	// 先检查UTF-8有效性
	if utf8.Valid(data) {
		for i := 0; i < len(data); {
			r, size := utf8.DecodeRune(data[i:])

			// 允许：可打印字符、空格、制表符、换行符、回车符
			if !unicode.IsPrint(r) &&
				!unicode.IsSpace(r) &&
				r != '\t' &&
				r != '\n' &&
				r != '\r' {
				return false
			}
			i += size
		}
		return true
	}

	// 非UTF-8时检查ASCII
	return isASCII(data)
}

// isASCII 检查是否全部为ASCII可打印字符或允许的控制字符
func isASCII(data []byte) bool {
	for _, b := range data {
		if b < 0x20 {
			// 只允许的ASCII控制字符：\t, \n, \r
			if b != 0x09 && b != 0x0A && b != 0x0D {
				return false
			}
		} else if b > 0x7E {
			// 非ASCII字符
			return false
		}
	}
	return true
}

func CountFiles(rootPath string, ignorePathList []string) (int64, error) {
	totalFiles := int64(0)
	err := filepath.WalkDir(rootPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			log.Logger.Error().Err(err).Str("path", path).Msg("Error during count walk")
			return nil // Log but continue
		}
		log.Logger.Debug().Str("path", path).Bool("is_dir", d.IsDir()).Msg("Visiting path")
		absPath, err := filepath.Abs(path)
		if err != nil {
			log.Logger.Warn().Err(err).Str("path", path).Msg("Failed to get absolute path")
			return nil
		}
		for _, igp := range ignorePathList {
			if strings.HasPrefix(absPath, igp) {
				if d.IsDir() {
					log.Logger.Debug().Str("path", path).Msg("Skipping gocleanPath directory")
					return filepath.SkipDir
				}
				return nil
			}
		}

		if !d.IsDir() {
			totalFiles++
			log.Logger.Debug().Str("path", path).Msg("Counting file")
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return totalFiles, nil
}
