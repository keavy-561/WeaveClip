package ai

import (
	"math"
	"strconv"
)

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
	if changed {
		recomputeTimelineDuration(dsl)
	}
	return changed
}

func recomputeTimelineDuration(dsl *DSLTimeline) {
	maxEnd := 0.0
	for ti := range dsl.Tracks {
		for _, clip := range dsl.Tracks[ti].Clips {
			if clip.End > maxEnd {
				maxEnd = clip.End
			}
		}
	}
	if maxEnd > 0 {
		dsl.Duration = maxEnd
	}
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

// MapSourceBeatsToTimeline 把素材源时间上的节奏点映射到成片时间轴：
// timeline = clip.Start + (sourceBeat - trimIn) / speed，并丢弃落在 clip 窗口外的点。
func MapSourceBeatsToTimeline(clip DSLClip, sourceBeats []float64) []float64 {
	speed := clip.Speed
	if speed <= 0 {
		speed = 1
	}
	trimIn := clip.TrimIn
	if trimIn < 0 {
		trimIn = 0
	}
	trimOut := clip.TrimOut
	if trimOut <= trimIn {
		trimOut = trimIn + (clip.End-clip.Start)*speed
	}
	out := make([]float64, 0, len(sourceBeats))
	for _, src := range sourceBeats {
		if src < trimIn-0.001 || src > trimOut+0.001 {
			continue
		}
		tl := clip.Start + (src-trimIn)/speed
		if tl < clip.Start-0.001 || tl > clip.End+0.001 {
			continue
		}
		out = append(out, tl)
	}
	return out
}

// TimelineBeatsFromSoundtrack 只使用时间线上实际出现的音轨片段，并把源节奏点映射到成片时间。
func TimelineBeatsFromSoundtrack(dsl *DSLTimeline, assetBeats map[string][]float64) []float64 {
	if dsl == nil || len(assetBeats) == 0 {
		return nil
	}
	out := make([]float64, 0, 32)
	for ti := range dsl.Tracks {
		if dsl.Tracks[ti].Type != "audio" {
			continue
		}
		for _, clip := range dsl.Tracks[ti].Clips {
			key := clipAssetKeyString(clip.AssetID)
			beats := assetBeats[key]
			if len(beats) == 0 {
				continue
			}
			out = append(out, MapSourceBeatsToTimeline(clip, beats)...)
		}
	}
	return out
}

func clipAssetKeyString(assetID any) string {
	switch v := assetID.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatInt(int64(v), 10)
	case int:
		return strconv.Itoa(v)
	default:
		return ""
	}
}
