package previewer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"os/exec"
	"strconv"
	"time"
)

// getVideoDuration 使用 ffprobe 获取视频时长（秒）
func getVideoDuration(ctx context.Context, inputPath string) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx,
		"ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "json",
		inputPath,
	)

	output, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("ffprobe failed: %v", err)
	}

	var result struct {
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		return 0, fmt.Errorf("failed to parse ffprobe output: %v", err)
	}

	duration, err := strconv.ParseFloat(result.Format.Duration, 64)
	if err != nil {
		return 0, fmt.Errorf("failed to parse duration: %v", err)
	}

	if duration <= 0 {
		return 0, fmt.Errorf("invalid video duration: %v", duration)
	}

	return duration, nil
}

// validateVideo 使用 ffprobe 验证视频文件是否有效
func validateVideo(ctx context.Context, inputPath string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx,
		"ffprobe",
		"-v", "error",
		"-show_streams",
		"-of", "json",
		inputPath,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("video validation failed: %v, stderr: %s", err, string(output))
	}

	var result struct {
		Streams []struct {
			CodecType string `json:"codec_type"`
			CodecName string `json:"codec_name"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		return fmt.Errorf("failed to parse ffprobe output: %v", err)
	}

	hasVideo := false
	for _, stream := range result.Streams {
		if stream.CodecType == "video" && stream.CodecName != "" {
			hasVideo = true
			break
		}
	}
	if !hasVideo {
		return fmt.Errorf("no valid video stream found")
	}

	return nil
}

// readVideo 从视频中间时间点提取一帧，返回 image.Image
// inputPath: 输入视频文件路径
// 返回 image.Image 和错误
func readVideo(inputPath string) (image.Image, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 验证视频文件
	if err := validateVideo(ctx, inputPath); err != nil {
		return nil, fmt.Errorf("invalid video file: %v", err)
	}

	// 获取视频时长
	duration, err := getVideoDuration(ctx, inputPath)
	if err != nil {
		return nil, fmt.Errorf("failed to get duration: %v", err)
	}

	// 尝试从中间时间点提取帧
	middleTime := duration / 2.0
	img, err := extractFrame(ctx, inputPath, middleTime)
	if err != nil {
		// 降级策略：尝试从开头提取帧
		img, fallbackErr := extractFrame(ctx, inputPath, 0)
		if fallbackErr != nil {
			return nil, fmt.Errorf("failed to extract frame from middle: %v, fallback failed: %v", err, fallbackErr)
		}
		return img, nil
	}

	return img, nil
}

// extractFrame 从指定时间点提取一帧
func extractFrame(ctx context.Context, inputPath string, timeSec float64) (image.Image, error) {
	timeStr := fmt.Sprintf("%.3f", timeSec)

	args := []string{
		"-ss", timeStr,
		"-i", inputPath,
		"-vframes", "1",
		"-c:v", "mjpeg",
		"-q:v", "8",
		"-f", "image2pipe",
		"-threads", "1",
		"-loglevel", "error",
		"pipe:",
	}

	cmd := exec.CommandContext(ctx, "ffmpeg", args...)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to get stdout pipe: %v", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to get stderr pipe: %v", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start ffmpeg: %v", err)
	}

	const maxBufferSize = 2 * 1024 * 1024 // 2MB
	var buf bytes.Buffer
	buf.Grow(maxBufferSize)

	var stderrBuf bytes.Buffer
	errChan := make(chan error, 1)
	go func() {
		_, err := io.Copy(&stderrBuf, stderr)
		if err != nil {
			errChan <- fmt.Errorf("failed to read stderr: %v", err)
		} else {
			errChan <- nil
		}
	}()

	_, err = io.Copy(&buf, stdout)
	if err != nil {
		cmd.Process.Kill()
		return nil, fmt.Errorf("failed to read stdout: %v", err)
	}

	if err := cmd.Wait(); err != nil {
		if stderrErr := <-errChan; stderrErr != nil {
			return nil, fmt.Errorf("ffmpeg failed: %v, stderr: %s", err, stderrBuf.String())
		}
		return nil, fmt.Errorf("ffmpeg command failed: %v, stderr: %s", err, stderrBuf.String())
	}

	if stderrErr := <-errChan; stderrErr != nil {
		return nil, stderrErr
	}

	if buf.Len() == 0 {
		return nil, fmt.Errorf("no data received from ffmpeg")
	}

	img, err := jpeg.Decode(&buf)
	if err != nil {
		return nil, fmt.Errorf("failed to decode JPEG: %v", err)
	}

	return img, nil
}
