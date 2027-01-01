package media

import (
	"context"
	"math"
)

const (
	alignMaxLagFrames     = 500 // ±5s at 100Hz
	alignMinOverlapFrames = 150 // 1.5s
	alignMinOverlapRatio  = 0.40
)

// AlignResult 两路音频的互相关对齐结果。OffsetSec > 0 表示 target 相对 reference 滞后。
type AlignResult struct {
	OffsetSec float64 `json:"offsetSec"`
	Score     float64 `json:"score"`
}

// AlignAudio 用能量包络互相关估计 target 相对 reference 的时间偏移。
func AlignAudio(ctx context.Context, tools Tools, referenceFile, targetFile string) (*AlignResult, error) {
	ref, err := DecodeFrameEnergies(ctx, tools, referenceFile, defaultPCMRate)
	if err != nil {
		return nil, err
	}
	tgt, err := DecodeFrameEnergies(ctx, tools, targetFile, defaultPCMRate)
	if err != nil {
		return nil, err
	}
	return AlignEnergies(ref, tgt), nil
}

// AlignPCM 在 ±5 秒窗口内对 100Hz 能量包络做归一化互相关。
func AlignPCM(reference, target []float32, sampleRate int) *AlignResult {
	if sampleRate <= 0 || len(reference) == 0 || len(target) == 0 {
		return &AlignResult{}
	}
	hop := analysisHop(sampleRate)
	return AlignEnergies(frameEnergies(reference, hop), frameEnergies(target, hop))
}

// AlignEnergies 对已计算的能量包络做互相关；重叠不足时返回零分，避免短瞬态误匹配。
func AlignEnergies(a, b []float64) *AlignResult {
	out := &AlignResult{}
	if len(a) == 0 || len(b) == 0 {
		return out
	}
	bestLag := 0
	best := -1.0
	for lag := -alignMaxLagFrames; lag <= alignMaxLagFrames; lag++ {
		score := correlateAt(a, b, lag)
		if score > best {
			best = score
			bestLag = lag
		}
	}
	if best < 0 {
		best = 0
	}
	out.OffsetSec = float64(bestLag) / float64(energyHopHz)
	out.Score = best
	return out
}

func correlateAt(a, b []float64, lag int) float64 {
	var dot, na, nb float64
	n := 0
	for i := 0; i < len(a); i++ {
		j := i + lag
		if j < 0 || j >= len(b) {
			continue
		}
		dot += a[i] * b[j]
		na += a[i] * a[i]
		nb += b[j] * b[j]
		n++
	}
	need := alignMinOverlapFrames
	shorter := len(a)
	if len(b) < shorter {
		shorter = len(b)
	}
	if ratioNeed := int(float64(shorter) * alignMinOverlapRatio); ratioNeed > need {
		need = ratioNeed
	}
	if n < need || na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}
