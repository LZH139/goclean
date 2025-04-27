package mem

import (
	"bytes"
	"fmt"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/google/pprof/profile"
)

var profileLock sync.Mutex

func StartMemoryMonitor(threshold uint64, interval time.Duration, sampleRate int, topN int) {
	runtime.MemProfileRate = sampleRate

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for range ticker.C {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)

			if m.HeapAlloc >= threshold {
				fmt.Printf("[实时] 当前堆内存使用: %s (阈值: %s)\n",
					humanize.Bytes(m.HeapAlloc),
					humanize.Bytes(threshold))
				dumpHeapProfile(topN)
			}
		}
	}()
}

func dumpHeapProfile(topN int) {
	profileLock.Lock()
	defer profileLock.Unlock()

	var buf bytes.Buffer
	if err := pprof.WriteHeapProfile(&buf); err != nil {
		fmt.Printf("写入堆Profile失败: %v\n", err)
		return
	}

	p, err := profile.Parse(&buf)
	if err != nil {
		fmt.Printf("解析Profile失败: %v\n", err)
		return
	}

	bytesIndex := -1
	for i, st := range p.SampleType {
		if st.Type == "inuse_space" {
			bytesIndex = i
			break
		}
	}
	if bytesIndex == -1 {
		fmt.Println("找不到 inuse_space 内存指标")
		return
	}

	type callChain struct {
		locations []string
		bytes     int64
	}

	chains := make(map[string]*callChain)

	for _, sample := range p.Sample {
		value := sample.Value[bytesIndex]
		if len(sample.Location) == 0 {
			continue
		}

		var locations []string
		var prevLoc string // 用于去重的临时变量

		// 从外层到内层遍历并去重
		for i := len(sample.Location) - 1; i >= 0; i-- {
			loc := sample.Location[i]
			if len(loc.Line) == 0 {
				currentLoc := "unknown"
				if currentLoc != prevLoc {
					locations = append(locations, currentLoc)
					prevLoc = currentLoc
				}
				continue
			}

			line := loc.Line[0]
			file := filepath.Base(line.Function.Filename)
			if file == "" {
				file = "unknown"
			}
			funcName := line.Function.Name
			if funcName == "" {
				funcName = "unknown"
			}
			currentLoc := fmt.Sprintf("%s:%d @ %s", file, line.Line, funcName)

			// 去除连续重复的调用位置
			if currentLoc != prevLoc {
				locations = append(locations, currentLoc)
				prevLoc = currentLoc
			}
		}

		if len(locations) == 0 {
			continue
		}

		// 生成唯一键（使用完整路径）
		key := strings.Join(locations, "→")
		if _, exists := chains[key]; !exists {
			chains[key] = &callChain{
				locations: locations,
				bytes:     0,
			}
		}
		chains[key].bytes += value
	}

	// 转换为切片并排序
	var sorted []*callChain
	for _, chain := range chains {
		sorted = append(sorted, chain)
	}
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].bytes > sorted[j].bytes
	})

	// 计算总和
	var total int64
	for _, entry := range sorted {
		total += entry.bytes
	}
	fmt.Printf("当前存活对象内存分布（总和: %s）:\n", humanize.Bytes(uint64(total)))

	// 处理topN参数有效性
	if topN < 1 {
		topN = 10
	}
	if topN > len(sorted) {
		topN = len(sorted)
	}

	// 格式优化输出
	for i := 0; i < topN; i++ {
		entry := sorted[i]
		// 首行显示
		fmt.Printf("[%2d] %12s - %s\n",
			i+1,
			humanize.Bytes(uint64(entry.bytes)),
			entry.locations[0])

		// 后续行缩进显示
		if len(entry.locations) > 1 {
			for _, loc := range entry.locations[1:] {
				fmt.Printf("%s%s\n",
					strings.Repeat(" ", 28), // 28字符对齐
					loc)
			}
		}
	}
	fmt.Println(strings.Repeat("-", 80))
}
