package utils

import (
	"github.com/klauspost/compress/zstd"
	"sync"
)

var encoderPool = sync.Pool{
	New: func() interface{} {
		encoder, _ := zstd.NewWriter(nil,
			zstd.WithEncoderLevel(zstd.SpeedDefault),
			zstd.WithLowerEncoderMem(true),
			zstd.WithWindowSize(512<<10),
		)
		return encoder
	},
}

// Compress 压缩数据
func Compress(data []byte) ([]byte, error) {
	encoder := encoderPool.Get().(*zstd.Encoder)
	defer encoderPool.Put(encoder)
	return encoder.EncodeAll(data, nil), nil
}
