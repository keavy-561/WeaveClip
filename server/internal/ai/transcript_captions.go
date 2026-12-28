package ai

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/weaveclip/server/internal/model"
)

// TranscriptSegment 语音转写中的一个带时间戳语句（秒）。
type TranscriptSegment struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

// CanvasForRatio 根据画幅比例返回 1080p 级别画布尺寸。
func CanvasForRatio(ratio string) DSLCanvas {
	switch strings.TrimSpace(ratio) {
	case "16:9":
		return DSLCanvas{Width: 1920, Height: 1080}
	case "1:1":
		return DSLCanvas{Width: 1080, Height: 1080}
	default:
		return DSLCanvas{Width: 1080, Height: 1920}
	}
}

func extractFromMap(m map[string]any) ([]TranscriptSegment, string) {
	segs := make([]TranscriptSegment, 0, 16)
	if rawSegs, ok := m["segments"].([]any); ok {
		for _, item := range rawSegs {
			obj, ok := item.(map[string]any)
			if !ok {
				continue
			}
			start, _ := obj["start"].(float64)
			end, _ := obj["end"].(float64)
			text, _ := obj["text"].(string)
			text = strings.TrimSpace(text)
			if text != "" && end > start {
				segs = append(segs, TranscriptSegment{Start: start, End: end, Text: text})
			}
		}
	}
	full, _ := m["text"].(string)
	return segs, strings.TrimSpace(full)
}

// ExtractTranscriptSegments 从素材 Analysis JSONB（优先）或 Transcript 字段解析 ASR 分段。
func ExtractTranscriptSegments(a model.Asset) []TranscriptSegment {
	for _, raw := range [][]byte{a.Analysis, a.Transcript} {
		if len(raw) == 0 {
			continue
		}
		var m map[string]any
		if json.Unmarshal(raw, &m) != nil {
			continue
		}
		if trObj, ok := m["transcript"].(map[string]any); ok {
			if segs, _ := extractFromMap(trObj); len(segs) > 0 {
				sort.SliceStable(segs, func(i, j int) bool { return segs[i].Start < segs[j].Start })
				return segs
			}
		}
		if segs, _ := extractFromMap(m); len(segs) > 0 {
			sort.SliceStable(segs, func(i, j int) bool { return segs[i].Start < segs[j].Start })
			return segs
		}
	}
	return nil
}

// ExtractTranscriptText 返回素材转写纯文本。
func ExtractTranscriptText(a model.Asset) string {
	for _, raw := range [][]byte{a.Analysis, a.Transcript} {
		if len(raw) == 0 {
			continue
		}
		var m map[string]any
		if json.Unmarshal(raw, &m) != nil {
			continue
		}
		if trObj, ok := m["transcript"].(map[string]any); ok {
			_, full := extractFromMap(trObj)
			if full != "" {
				return full
			}
		}
		if _, full := extractFromMap(m); full != "" {
			return full
		}
	}
	var plain string
	if len(a.Transcript) > 0 && json.Unmarshal(a.Transcript, &plain) == nil {
		return strings.TrimSpace(plain)
	}
	return ""
}

// BuildTranscriptCaptions 把各素材的 ASR 分段按其在主视频轨上的裁剪起点、倍速和时间线位置
// 映射为不重叠的字幕片段（text 类型 DSLClip）。只把源素材区间内的语音映射到对应播放窗口。
func BuildTranscriptCaptions(dsl *DSLTimeline, assets []model.Asset) []DSLClip {
	if dsl == nil || len(dsl.Tracks) == 0 {
		return nil
	}
	byID := make(map[string]model.Asset, len(assets))
	for _, a := range assets {
		byID[strconv.FormatUint(uint64(a.ID), 10)] = a
	}
	type interval struct {
		start float64
		end   float64
		text  string
	}
	var out []interval
	for ti := range dsl.Tracks {
		tr := &dsl.Tracks[ti]
		if tr.Type != "video" || tr.ID != mainVideoTrackID(dsl) {
			continue
		}
		for _, clip := range tr.Clips {
			asset, ok := byID[assetIDString(clip)]
			if !ok {
				continue
			}
			segs := ExtractTranscriptSegments(asset)
			if len(segs) == 0 {
				continue
			}
			speed := clip.Speed
			if speed <= 0 {
				speed = 1
			}
			trimIn := clip.TrimIn
			clipDur := clip.End - clip.Start
			srcStart, srcEnd := trimIn, trimIn+clipDur*speed
			for _, seg := range segs {
				ovStart := seg.Start
				if ovStart < srcStart {
					ovStart = srcStart
				}
				ovEnd := seg.End
				if ovEnd > srcEnd {
					ovEnd = srcEnd
				}
				if ovEnd-ovStart < 0.05 {
					continue
				}
				tlStart := clip.Start + (ovStart-trimIn)/speed
				tlEnd := clip.Start + (ovEnd-trimIn)/speed
				if tlEnd-tlStart < 0.35 {
					tlEnd = tlStart + 0.35
				}
				if tlEnd > dsl.Duration {
					tlEnd = dsl.Duration
				}
				if tlEnd > tlStart {
					out = append(out, interval{start: round3(tlStart), end: round3(tlEnd), text: seg.Text})
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].start < out[j].start })
	// 同轨字幕不可重叠（DSL.Validate 强制校验），重叠时把前一句尾部裁到下一句起点
	clips := make([]DSLClip, 0, len(out))
	for i, it := range out {
		st, en := it.start, it.end
		if len(clips) > 0 && st < clips[len(clips)-1].End {
			st = clips[len(clips)-1].End
		}
		if i+1 < len(out) && out[i+1].start > st && out[i+1].start < en {
			en = round3(out[i+1].start)
		}
		if en-st < 0.2 {
			continue
		}
		clips = append(clips, DSLClip{
			ID:    "asr-cap-" + strconv.Itoa(len(clips)+1),
			Type:  "text",
			Start: st,
			End:   en,
			Text:  strings.TrimSpace(it.text),
		})
	}
	return clips
}

func mainVideoTrackID(dsl *DSLTimeline) string {
	for _, tr := range dsl.Tracks {
		if tr.ID == "v1-main" {
			return tr.ID
		}
	}
	for _, tr := range dsl.Tracks {
		if tr.ID == "v1" {
			return tr.ID
		}
	}
	for _, tr := range dsl.Tracks {
		if tr.Type == "video" {
			return tr.ID
		}
	}
	return ""
}

func assetIDString(c DSLClip) string {
	return strings.TrimSpace(c.assetKey())
}

func round3(v float64) float64 {
	return float64(int(v*1000+0.5)) / 1000
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max]) + "…"
}
