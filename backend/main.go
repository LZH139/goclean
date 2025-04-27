package main

import (
	"embed"
	"flag"
	"fmt"
	"goclean/api"
	"goclean/log"
	_ "net/http/pprof"
	"os"
	"path/filepath"
	"runtime"
)

//go:embed web/dist/**
var frontendFiles embed.FS

const (
	// 默认端口
	defaultPort = "8080"
)

func main() {

	//go func() {
	//	http.ListenAndServe("localhost:6060", nil)
	//}()
	//mem.StartMemoryMonitor(100*1024*1024, 1*time.Second, 512*1024, 3)

	runtime.GOMAXPROCS(runtime.NumCPU())

	// 定义命令行参数
	var (
		scanPath string
		port     string
		help     bool
	)

	// 解析命令行参数
	flag.StringVar(&scanPath, "p", "", "Path to scan for cleaning (required)")
	flag.StringVar(&port, "port", defaultPort, "Port to run the API server on")
	flag.BoolVar(&help, "h", false, "Show help")
	flag.Parse()

	// 显示帮助
	if help {
		showHelp()
		return
	}

	// 验证扫描路径是否提供
	if scanPath == "" {
		log.Error().Msg("Scan path is required. Use -p to specify a path.")
		fmt.Println("Error: Scan path is required. Use -p to specify a path.")
		showHelp()
		os.Exit(1)
	}

	// 验证扫描路径
	absPath, err := filepath.Abs(scanPath)
	if err != nil {
		log.Fatal().Err(err).Str("path", scanPath).Msg("Error resolving path")
	}

	// 检查路径是否存在
	if _, err := os.Stat(absPath); os.IsNotExist(err) {
		log.Fatal().Str("path", absPath).Msg("Path does not exist")
	}

	// 初始化API，传递嵌入的文件系统
	apiServer := api.NewAPI(absPath, frontendFiles)

	// 输出启动信息
	log.Info().Msg("GoClean started")
	log.Info().Str("path", absPath).Msg("Scanning path")
	log.Info().Str("port", port).Msg("API server running")
	log.Info().Str("url", "http://localhost:"+port).Msg("API available at")

	// 启动API服务器
	if err := apiServer.Start(port); err != nil {
		log.Fatal().Err(err).Msg("Failed to start API server")
	}
}

// showHelp 显示帮助信息
func showHelp() {
	fmt.Println("GoClean - A tool for finding and managing duplicate files and similar images")
	fmt.Println("\nUsage:")
	fmt.Println("  goclean -p <path> [options]")
	fmt.Println("\nOptions:")
	fmt.Println("  -p <path>    Path to scan for cleaning (required)")
	fmt.Println("  -port <port> Port to run the API server on (default: 8080)")
	fmt.Println("  -h           Show this help message")
	fmt.Println("\nExamples:")
	fmt.Println("  goclean -p /home/user/Pictures")
	fmt.Println("  goclean -p \"C:\\Users\\User\\Documents\" -port 3000")
}
