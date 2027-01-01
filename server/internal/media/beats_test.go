package media

import (
	"math"
	"testing"
)

func clickTrack(sampleRate int, bpm float64, seconds float64) []float32 {
	n := int(float64(sampleRate) * seconds)
	out := make([]float32, n)
	interval := int(float64(sampleRate) * 60 / bpm)
	if interval < 1 {
		interval = 1
	}
	for i := 0; i < n; i += interval {
		for k := 0; k < sampleRate/200 && i+k < n; k++ {
			out[i+k] = 0.9
		}
	}
	return out
}

func TestDetectBeatsFromPCM_ClickTrack(t *testing.T) {
	pcm := clickTrack(22050, 120, 4)
	grid := DetectBeatsFromPCM(pcm, 22050)
	if len(grid.Times) < 4 {
		t.Fatalf("expected several beats, got %v", grid.Times)
	}
	if grid.BPM < 100 || grid.BPM > 140 {
		t.Fatalf("expected ~120 BPM, got %v (times=%v)", grid.BPM, grid.Times)
	}
}

func burstTrack(sampleRate int, atSec, seconds float64) []float32 {
	n := int(seconds * float64(sampleRate))
	out := make([]float32, n)
	start := int(atSec * float64(sampleRate))
	width := sampleRate / 8
	for i := 0; i < width && start+i < n; i++ {
		out[start+i] = 0.85
	}
	return out
}

func TestAlignPCM_KnownDelay(t *testing.T) {
	ref := burstTrack(22050, 0.4, 3)
	delay := 22050 / 5 // 200ms
	tgt := make([]float32, len(ref)+delay)
	copy(tgt[delay:], ref)
	got := AlignPCM(ref, tgt, 22050)
	if math.Abs(got.OffsetSec-0.2) > 0.05 {
		t.Fatalf("expected ~0.2s offset, got %+v", got)
	}
	if got.Score < 0.5 {
		t.Fatalf("expected strong correlation, got %+v", got)
	}
}
