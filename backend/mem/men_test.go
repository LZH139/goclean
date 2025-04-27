package mem

import (
	"testing"
	"time"
)

// 示例用法
func TestFile1(t *testing.T) {
	StartMemoryMonitor(2*1024*1024, 1*time.Second, 512*1024)

	// 测试内存分配
	go func() {
		var data [][]byte
		for {
			data = append(data, make([]byte, 1<<19)) // 512KB
			time.Sleep(50 * time.Millisecond)
		}
	}()

	select {}
}
