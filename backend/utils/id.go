package utils

import (
	"encoding/binary"
	"errors"
	"sync"
)

// IDGenerator 是一个线程安全的ID生成器
type IDGenerator struct {
	currentID uint32
	mutex     sync.Mutex
}

// NewIDGenerator 创建一个新的ID生成器，默认从0开始
func NewIDGenerator() *IDGenerator {
	return &IDGenerator{
		currentID: 0,
	}
}

// NewIDGeneratorWithStart 创建一个新的ID生成器，从指定的起始ID开始
func NewIDGeneratorWithStart(startID uint32) (*IDGenerator, error) {
	if startID > 0xFFFFFFFF {
		return nil, errors.New("startID exceeds 4-byte limit")
	}
	return &IDGenerator{
		currentID: startID,
	}, nil
}

// NextID 生成下一个ID
func (g *IDGenerator) NextID() (uint32, error) {
	g.mutex.Lock()
	defer g.mutex.Unlock()

	if g.currentID == 0xFFFFFFFF {
		return 0, errors.New("ID space exhausted")
	}

	id := g.currentID
	g.currentID++
	return id, nil
}

// Reset 重置ID生成器到指定的起始ID
func (g *IDGenerator) Reset(startID uint32) error {
	g.mutex.Lock()
	defer g.mutex.Unlock()

	if startID > 0xFFFFFFFF {
		return errors.New("startID exceeds 4-byte limit")
	}

	g.currentID = startID
	return nil
}

// CurrentID 获取当前ID（不会增加计数器）
func (g *IDGenerator) CurrentID() uint32 {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	return g.currentID
}

type IDCompact struct {
	Data [12]byte
}

func (m *IDCompact) Set(id uint32, modTime int64) {
	binary.LittleEndian.PutUint32(m.Data[:4], id)
	binary.LittleEndian.PutUint64(m.Data[4:], uint64(modTime))
}

func (m *IDCompact) GetID() uint32 {
	return binary.LittleEndian.Uint32(m.Data[:4])
}

func (m *IDCompact) GetModTime() int64 {
	return int64(binary.LittleEndian.Uint64(m.Data[4:]))
}
