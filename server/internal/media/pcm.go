package media

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os/exec"
	"time"
)

const (
	defaultPCMRate = 22050
	// maxAnalysisSeconds 限制解码窗口，避免长素材把整段 PCM 读进内存（22.05kHz mono ≈ 5.3MB/分钟）。
	maxAnalysisSeconds = 15 * 60
	energyHopHz        = 100
)

func analysisHop(sampleRate int) int {
	if sampleRate <= 0 {
		sampleRate = defaultPCMRate
	}
	hop := sampleRate / energyHopHz
	if hop < 1 {
		hop = 1
	}
	return hop
}

func maxPCMBytes(sampleRate int) int64 {
	if sampleRate <= 0 {
		sampleRate = defaultPCMRate
	}
	return int64(maxAnalysisSeconds) * int64(sampleRate) * 4
}

func startPCMDecode(ctx context.Context, tools Tools, localFile string, sampleRate int) (*exec.Cmd, io.ReadCloser, context.CancelFunc, error) {
	if sampleRate <= 0 {
		sampleRate = defaultPCMRate
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	cmd := exec.CommandContext(ctx, tools.FFmpeg,
		"-hide_banner", "-loglevel", "error",
		"-i", localFile, "-vn", "-ac", "1", "-ar", fmt.Sprintf("%d", sampleRate),
		"-t", fmt.Sprintf("%d", maxAnalysisSeconds),
		"-f", "f32le", "pipe:1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, nil, nil, fmt.Errorf("pcm pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, nil, nil, fmt.Errorf("decode pcm: %w", err)
	}
	return cmd, stdout, cancel, nil
}

// DecodeMonoPCM 用 ffmpeg 把素材音轨解码为单声道 float32 PCM。无音轨时返回空切片。
// 输出受 maxAnalysisSeconds / 字节上限约束，避免长上传耗尽内存。
func DecodeMonoPCM(ctx context.Context, tools Tools, localFile string, sampleRate int) ([]float32, error) {
	if sampleRate <= 0 {
		sampleRate = defaultPCMRate
	}
	cmd, stdout, cancel, err := startPCMDecode(ctx, tools, localFile, sampleRate)
	if err != nil {
		return nil, err
	}
	defer cancel()
	samples, readErr := readPCMSamples(stdout, maxPCMBytes(sampleRate))
	waitErr := cmd.Wait()
	if readErr != nil {
		return nil, readErr
	}
	if waitErr != nil && len(samples) == 0 {
		return nil, fmt.Errorf("decode pcm: %w", waitErr)
	}
	return samples, nil
}

// DecodeFrameEnergies 流式解码并直接产出 100Hz 能量包络，不保留整段 PCM。
func DecodeFrameEnergies(ctx context.Context, tools Tools, localFile string, sampleRate int) ([]float64, error) {
	if sampleRate <= 0 {
		sampleRate = defaultPCMRate
	}
	cmd, stdout, cancel, err := startPCMDecode(ctx, tools, localFile, sampleRate)
	if err != nil {
		return nil, err
	}
	defer cancel()
	energies, readErr := readFrameEnergies(stdout, sampleRate, maxPCMBytes(sampleRate))
	waitErr := cmd.Wait()
	if readErr != nil {
		return nil, readErr
	}
	if waitErr != nil && len(energies) == 0 {
		return nil, fmt.Errorf("decode pcm: %w", waitErr)
	}
	return energies, nil
}

func readPCMSamples(r io.Reader, maxBytes int64) ([]float32, error) {
	if maxBytes <= 0 {
		maxBytes = maxPCMBytes(defaultPCMRate)
	}
	limited := io.LimitReader(r, maxBytes+4)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("read pcm: %w", err)
	}
	if int64(len(raw)) > maxBytes {
		raw = raw[:maxBytes]
	}
	n := len(raw) / 4
	samples := make([]float32, n)
	for i := 0; i < n; i++ {
		samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4 : i*4+4]))
	}
	return samples, nil
}

func readFrameEnergies(r io.Reader, sampleRate int, maxBytes int64) ([]float64, error) {
	hop := analysisHop(sampleRate)
	frameBytes := hop * 4
	buf := make([]byte, frameBytes)
	limited := io.LimitReader(r, maxBytes)
	out := make([]float64, 0, 1024)
	var read int64
	for {
		n, err := io.ReadFull(limited, buf)
		if n >= 4 {
			usable := n - n%4
			read += int64(usable)
			out = append(out, frameEnergyBytes(buf[:usable]))
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read pcm frames: %w", err)
		}
		if read >= maxBytes {
			break
		}
	}
	return out, nil
}

func frameEnergyBytes(raw []byte) float64 {
	n := len(raw) / 4
	if n == 0 {
		return 0
	}
	var sum float64
	for i := 0; i < n; i++ {
		v := float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4 : i*4+4])))
		sum += v * v
	}
	return math.Sqrt(sum / float64(n))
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
