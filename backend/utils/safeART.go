package utils

import (
	art "github.com/plar/go-adaptive-radix-tree/v2"
	"runtime"
	"sync"
)

// SafeART 线程安全的 Adaptive Radix Tree 封装
type SafeART struct {
	tree art.Tree
	mu   sync.RWMutex
}

// NewSafeART 创建新的线程安全 ART 实例
func NewSafeART() *SafeART {
	return &SafeART{
		tree: art.New(),
	}
}

// Insert 插入键值对（写锁保护）
func (s *SafeART) Insert(key []byte, value interface{}) (oldValue interface{}, updated bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tree.Insert(key, value)
}

// Delete 删除键（写锁保护）
func (s *SafeART) Delete(key []byte) (value interface{}, deleted bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tree.Delete(key)
}

// Search 查找键（读锁保护）
func (s *SafeART) Search(key []byte) (value interface{}, found bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tree.Search(key)
}

// Minimum 返回最小键值对（读锁保护）
func (s *SafeART) Minimum() (art.Value, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tree.Minimum()
}

// Maximum 返回最大键值对（读锁保护）
func (s *SafeART) Maximum() (art.Value, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tree.Maximum()
}

// Size 返回树的大小（读锁保护）
func (s *SafeART) Size() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tree.Size()
}

// ForEach 遍历所有键值对（读锁保护）
func (s *SafeART) ForEach(callback art.Callback, options ...int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	s.tree.ForEach(callback, options...)
}

// ForEachPrefix 按前缀遍历（读锁保护）
func (s *SafeART) ForEachPrefix(keyPrefix art.Key, callback art.Callback, options ...int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	s.tree.ForEachPrefix(keyPrefix, callback, options...)
}

// Reset 清空树并重置为新实例（写锁保护）
func (s *SafeART) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tree = art.New()
	runtime.GC()
}
