package ai

import "math"

// SnapMainTrackToBeats 把主视频轨切点吸附到最近的节奏点，保持片段连续且最短 0.4s。
// beats 为成片时间轴上的秒；window 为最大吸附距离。
func SnapMainTrackToBeats(dsl *DSLTimeline, beats []float64, window float64) bool {
	if dsl == nil || len(beats) == 0 {
		return false
	}
	if window <= 0 {
		window = 0.12
	}
	main := firstVideoTrackForOps(dsl)
	if main == nil || len(main.Clips) < 2 {
		return false
	}
	changed := false
	cursor := main.Clips[0].Start
	if cursor < 0 {
		cursor = 0
	}
	for i := range main.Clips {
		clip := &main.Clips[i]
		dur := clip.End - clip.Start
		if dur <= 0 {
			dur = 0.4
		}
		end := cursor + dur
		if i < len(main.Clips)-1 {
			if snapped, ok := nearestBeat(beats, end, window); ok && snapped > cursor+0.4 {
				end = snapped
				changed = true
			}
		}
		speed := clip.Speed
		if speed <= 0 {
			speed = 1
		}
		clip.Start = cursor
		clip.End = end
		if clip.TrimOut > clip.TrimIn {
			clip.TrimOut = clip.TrimIn + (end-cursor)*speed
		}
		cursor = end
	}
	if cursor > dsl.Duration {
		dsl.Duration = cursor
	}
	return changed
}

func nearestBeat(beats []float64, t, window float64) (float64, bool) {
	best := 0.0
	bestDist := window + 1
	for _, b := range beats {
		d := math.Abs(b - t)
		if d < bestDist {
			bestDist = d
			best = b
		}
	}
	if bestDist <= window {
		return best, true
	}
	return t, false
}
