package media

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os/exec"
	"time"
)

const defaultPCMRate = 22050

// DecodeMonoPCM 用 ffmpeg 把素材音轨解码为单声道 float32 PCM。无音轨时返回空切片。
func DecodeMonoPCM(ctx context.Context, tools Tools, localFile string, sampleRate int) ([]float32, error) {
	if sampleRate <= 0 {
		sampleRate = defaultPCMRate
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, tools.FFmpeg,
		"-hide_banner", "-loglevel", "error",
		"-i", localFile, "-vn", "-ac", "1", "-ar", fmt.Sprintf("%d", sampleRate),
		"-f", "f32le", "pipe:1")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("decode pcm: %w", err)
	}
	if len(out) < 4 {
		return nil, nil
	}
	n := len(out) / 4
	samples := make([]float32, n)
	for i := 0; i < n; i++ {
		samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(out[i*4 : i*4+4]))
	}
	return samples, nil
}

func frameEnergies(samples []float32, hop int) []float64 {
	if hop <= 0 {
		hop = 1
	}
	n := (len(samples) + hop - 1) / hop
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		start := i * hop
		end := start + hop
		if end > len(samples) {
			end = len(samples)
		}
		var sum float64
		for _, s := range samples[start:end] {
			v := float64(s)
			sum += v * v
		}
		if end > start {
			out[i] = math.Sqrt(sum / float64(end-start))
		}
	}
	return out
}
