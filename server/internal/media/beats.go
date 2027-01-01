package media

import (
	"context"
	"math"
	"sort"
)

// BeatGrid 音频踩点结果。
type BeatGrid struct {
	Times []float64 `json:"times"`
	BPM   float64   `json:"bpm"`
}

// DetectBeats 从本地音视频文件检测节奏点（能量起音峰值）。
func DetectBeats(ctx context.Context, tools Tools, localFile string) (*BeatGrid, error) {
	samples, err := DecodeMonoPCM(ctx, tools, localFile, defaultPCMRate)
	if err != nil {
		return nil, err
	}
	return DetectBeatsFromPCM(samples, defaultPCMRate), nil
}

// DetectBeatsFromPCM 对单声道 PCM 做起音检测并估计 BPM。
func DetectBeatsFromPCM(samples []float32, sampleRate int) *BeatGrid {
	grid := &BeatGrid{Times: []float64{}}
	if sampleRate <= 0 || len(samples) < sampleRate/10 {
		return grid
	}
	hop := sampleRate / 100 // 10ms
	if hop < 1 {
		hop = 1
	}
	energy := frameEnergies(samples, hop)
	if len(energy) < 8 {
		return grid
	}
	onset := make([]float64, len(energy))
	for i := 1; i < len(energy); i++ {
		d := energy[i] - energy[i-1]
		if d > 0 {
			onset[i] = d
		}
	}
	window := 20 // 200ms
	minGap := 28 // 280ms，约 214 BPM 上限
	times := make([]float64, 0, 32)
	last := -minGap
	for i := 1; i < len(onset)-1; i++ {
		lo := i - window
		if lo < 0 {
			lo = 0
		}
		hi := i + window
		if hi > len(onset) {
			hi = len(onset)
		}
		var sum, sumSq float64
		count := 0
		for j := lo; j < hi; j++ {
			sum += onset[j]
			sumSq += onset[j] * onset[j]
			count++
		}
		mean := sum / float64(count)
		variance := sumSq/float64(count) - mean*mean
		if variance < 0 {
			variance = 0
		}
		thresh := mean + 1.4*math.Sqrt(variance)
		if thresh < 0.01 {
			thresh = 0.01
		}
		if onset[i] >= thresh && onset[i] >= onset[i-1] && onset[i] >= onset[i+1] && i-last >= minGap {
			times = append(times, float64(i*hop)/float64(sampleRate))
			last = i
		}
	}
	grid.Times = times
	grid.BPM = estimateBPM(times)
	return grid
}

func estimateBPM(times []float64) float64 {
	if len(times) < 3 {
		return 0
	}
	ivals := make([]float64, 0, len(times)-1)
	for i := 1; i < len(times); i++ {
		d := times[i] - times[i-1]
		if d >= 0.28 && d <= 1.2 {
			ivals = append(ivals, d)
		}
	}
	if len(ivals) == 0 {
		return 0
	}
	sort.Float64s(ivals)
	median := ivals[len(ivals)/2]
	if median <= 0 {
		return 0
	}
	bpm := 60 / median
	for bpm < 70 {
		bpm *= 2
	}
	for bpm > 180 {
		bpm /= 2
	}
	return math.Round(bpm*10) / 10
}
