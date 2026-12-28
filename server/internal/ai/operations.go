package ai

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// Operation 对话编辑操作类型（对齐 development-plan §10.2 与前端 types/ai.ts）。
// 支持 6 种：replace | trim | delete | reorder | add_caption | change_music。
type Operation struct {
	Type         string   `json:"type"`
	ClipID       string   `json:"clipId,omitempty"`
	AssetID      string   `json:"assetId,omitempty"`      // replace / change_music
	TrimIn       *float64 `json:"trimIn,omitempty"`       // trim
	TrimOut      *float64 `json:"trimOut,omitempty"`      // trim
	NewIndex     *int     `json:"newIndex,omitempty"`     // reorder（目标下标）
	TargetClipID string   `json:"targetClipId,omitempty"` // reorder（放到目标 clip 之前）
	Caption      string   `json:"caption,omitempty"`      // add_caption
	Speed        *float64 `json:"speed,omitempty"`        // change_speed
	Volume       *float64 `json:"volume,omitempty"`       // change_volume
	Brightness   *float64 `json:"brightness,omitempty"`   // adjust_color
	Contrast     *float64 `json:"contrast,omitempty"`     // adjust_color
	Transition   string   `json:"transition,omitempty"`   // set_transition
	TrackID      string   `json:"trackId,omitempty"`      // add_clip 指定轨道
	Start        *float64 `json:"start,omitempty"`        // add_clip / add_caption 起点
	Duration     *float64 `json:"duration,omitempty"`     // add_clip 时长
	Reply        string   `json:"-"`                      // 附带说明不入库到 operation
}

// ChatAgentOutput LLM 对话编辑的结构化输出。
type ChatAgentOutput struct {
	Message    string      `json:"message"`
	Operations []Operation `json:"operations"`
}

const ChatSystem = `你是视频时间线对话编辑器。根据当前时间线、素材列表和用户指令，输出 JSON：
{message: "给用户的简短说明", operations: [...]}。
operations 支持以下类型：
{"type":"replace","clipId":"c1","assetId":"3"} 替换片段素材；
{"type":"trim","clipId":"c1","trimIn":1,"trimOut":4} 修剪源素材区间（秒）；
{"type":"delete","clipId":"c1"} 删除片段；
{"type":"reorder","clipId":"c1","newIndex":0} 在轨道内移动到指定下标；
{"type":"add_caption","caption":"文本","start":0,"end":3} 添加字幕（也可带 clipId 对齐片段）；
{"type":"change_music","assetId":"5"} 更换背景音乐（audio 轨）；
{"type":"change_speed","clipId":"c1","speed":1.5} 设置片段倍速（0.25~4）；
{"type":"change_volume","clipId":"c1","volume":0.6} 设置音量（0~2）；
{"type":"adjust_color","clipId":"c1","brightness":10,"contrast":-5} 调色（-100~100 百分比偏移，按需只传一个字段）；
{"type":"set_transition","clipId":"c1","transition":"fade"} 设置与下一片段的转场（fade/dissolve/wipeleft/slideleft/fadewhite/circleopen 等，空串取消）；
{"type":"add_clip","assetId":"2","duration":5} 把素材库中另一个素材作为新片段加到主视频轨末尾（可选 start/trackId）。
没有可执行修改时 operations 返回空数组。只输出 JSON。`

// ParseChatAgentOutput 解析 LLM 输出。
func ParseChatAgentOutput(text string) (*ChatAgentOutput, error) {
	var out ChatAgentOutput
	if err := UnmarshalLooseJSON(text, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ApplyOperations 把操作序列应用到 DSL，返回更新后的 DSL（新对象）。
// 应用后对受影响轨道做时间轴归一化（按片段时长顺序紧凑排列）。
func ApplyOperations(dsl *DSLTimeline, ops []Operation) (*DSLTimeline, error) {
	if dsl == nil {
		return nil, fmt.Errorf("nil timeline")
	}
	// 深拷贝，避免改动调用方数据
	raw, err := json.Marshal(dsl)
	if err != nil {
		return nil, err
	}
	next := new(DSLTimeline)
	if err := json.Unmarshal(raw, next); err != nil {
		return nil, err
	}

	for _, op := range ops {
		switch op.Type {
		case "replace":
			clip := findClip(next, op.ClipID)
			if clip == nil {
				return nil, fmt.Errorf("clip %s not found", op.ClipID)
			}
			clip.AssetID = op.AssetID
		case "trim":
			clip := findClip(next, op.ClipID)
			if clip == nil {
				return nil, fmt.Errorf("clip %s not found", op.ClipID)
			}
			if op.TrimIn != nil {
				clip.TrimIn = *op.TrimIn
			}
			if op.TrimOut != nil {
				clip.TrimOut = *op.TrimOut
			}
			if clip.TrimOut <= clip.TrimIn {
				return nil, fmt.Errorf("invalid trim range [%f,%f)", clip.TrimIn, clip.TrimOut)
			}
			speed := clip.Speed
			if speed <= 0 {
				speed = 1
			}
			clip.End = clip.Start + (clip.TrimOut-clip.TrimIn)/speed
		case "delete":
			if !removeClip(next, op.ClipID) {
				return nil, fmt.Errorf("clip %s not found", op.ClipID)
			}
		case "reorder":
			if err := reorderClip(next, op.ClipID, op.TargetClipID, op.NewIndex); err != nil {
				return nil, err
			}
		case "add_caption":
			if strings.TrimSpace(op.Caption) == "" {
				return nil, fmt.Errorf("add_caption requires caption text")
			}
			textTrack := addCaptionTrack(next)
			start, end := 0.0, math.Min(5, next.Duration)
			if clip := findClip(next, op.ClipID); clip != nil {
				start, end = clip.Start, clip.End
			}
			if op.Start != nil {
				start = *op.Start
			}
			if op.Duration != nil && *op.Duration > 0 {
				end = start + *op.Duration
			}
			if end <= start {
				end = start + 2
			}
			textTrack.Clips = append(textTrack.Clips, DSLClip{
				ID:    fmt.Sprintf("caption-%d-%d", len(textTrack.Clips)+1, int(start*1000)),
				Type:  "text",
				Start: start,
				End:   end,
				Text:  op.Caption,
			})
		case "change_music":
			if op.AssetID == "" {
				return nil, fmt.Errorf("change_music requires assetId")
			}
			audioTrack := firstTrackOfType(next, "audio")
			if audioTrack == nil {
				next.Tracks = append(next.Tracks, DSLTrack{ID: "a1", Type: "audio", Name: "音乐", Clips: []DSLClip{}})
				audioTrack = &next.Tracks[len(next.Tracks)-1]
			}
			if len(audioTrack.Clips) > 0 {
				audioTrack.Clips[0].AssetID = op.AssetID
			} else {
				audioTrack.Clips = append(audioTrack.Clips, DSLClip{
					ID: "music-1", AssetID: op.AssetID, Type: "audio", Start: 0, End: math.Max(1, next.Duration),
				})
			}
		case "change_speed":
			clip := findClip(next, op.ClipID)
			if clip == nil {
				return nil, fmt.Errorf("clip %s not found", op.ClipID)
			}
			if op.Speed == nil || *op.Speed <= 0 || *op.Speed > 16 {
				return nil, fmt.Errorf("change_speed requires speed in (0, 16]")
			}
			sp := *op.Speed
			srcDur := clip.TrimOut - clip.TrimIn
			if srcDur > 0 {
				clip.End = clip.Start + srcDur/sp
			} else {
				oldSpeed := clip.Speed
				if oldSpeed <= 0 {
					oldSpeed = 1
				}
				clip.End = clip.Start + (clip.End-clip.Start)*(oldSpeed/sp)
			}
			clip.Speed = sp
		case "change_volume":
			clip := findClip(next, op.ClipID)
			if clip == nil {
				return nil, fmt.Errorf("clip %s not found", op.ClipID)
			}
			if op.Volume == nil || *op.Volume < 0 || *op.Volume > 2 {
				return nil, fmt.Errorf("change_volume requires volume in [0, 2]")
			}
			v := *op.Volume
			clip.Volume = &v
		case "adjust_color":
			clip := findClip(next, op.ClipID)
			if clip == nil {
				return nil, fmt.Errorf("clip %s not found", op.ClipID)
			}
			if op.Brightness != nil {
				b := math.Max(-100, math.Min(100, *op.Brightness))
				clip.Brightness = &b
			}
			if op.Contrast != nil {
				c := math.Max(-100, math.Min(100, *op.Contrast))
				clip.Contrast = &c
			}
		case "set_transition":
			clip := findClip(next, op.ClipID)
			if clip == nil {
				return nil, fmt.Errorf("clip %s not found", op.ClipID)
			}
			clip.Transition = strings.TrimSpace(op.Transition)
		case "add_clip":
			if op.AssetID == "" {
				return nil, fmt.Errorf("add_clip requires assetId")
			}
			var target *DSLTrack
			if op.TrackID != "" {
				for ti := range next.Tracks {
					if next.Tracks[ti].ID == op.TrackID && next.Tracks[ti].Type == "video" {
						target = &next.Tracks[ti]
						break
					}
				}
			}
			if target == nil {
				target = firstVideoTrackForOps(next)
			}
			if target == nil {
				next.Tracks = append(next.Tracks, DSLTrack{ID: "v1", Type: "video", Name: "主轨", Clips: []DSLClip{}})
				target = &next.Tracks[len(next.Tracks)-1]
			}
			dur := 5.0
			if op.Duration != nil && *op.Duration > 0 {
				dur = *op.Duration
			}
			st := 0.0
			for _, c := range target.Clips {
				if c.End > st {
					st = c.End
				}
			}
			if op.Start != nil && *op.Start >= 0 {
				st = *op.Start
			}
			target.Clips = append(target.Clips, DSLClip{
				ID:      fmt.Sprintf("clip-add-%d-%d", len(target.Clips)+1, int(st*1000+dur)),
				AssetID: op.AssetID,
				Type:    "video",
				Start:   st,
				End:     st + dur,
				TrimIn:  0,
				TrimOut: dur,
			})
		default:
			return nil, fmt.Errorf("unsupported operation type %q", op.Type)
		}
	}

	normalizeVideoTracks(next)
	return next, nil
}

func findClip(dsl *DSLTimeline, clipID string) *DSLClip {
	for ti := range dsl.Tracks {
		for ci := range dsl.Tracks[ti].Clips {
			if dsl.Tracks[ti].Clips[ci].ID == clipID {
				return &dsl.Tracks[ti].Clips[ci]
			}
		}
	}
	return nil
}

func removeClip(dsl *DSLTimeline, clipID string) bool {
	for ti := range dsl.Tracks {
		for ci := range dsl.Tracks[ti].Clips {
			if dsl.Tracks[ti].Clips[ci].ID == clipID {
				dsl.Tracks[ti].Clips = append(dsl.Tracks[ti].Clips[:ci], dsl.Tracks[ti].Clips[ci+1:]...)
				return true
			}
		}
	}
	return false
}

func reorderClip(dsl *DSLTimeline, clipID, targetClipID string, newIndex *int) error {
	for ti := range dsl.Tracks {
		clips := dsl.Tracks[ti].Clips
		idx := -1
		for ci := range clips {
			if clips[ci].ID == clipID {
				idx = ci
				break
			}
		}
		if idx < 0 {
			continue
		}
		clip := clips[idx]
		clips = append(clips[:idx], clips[idx+1:]...)
		pos := len(clips)
		switch {
		case targetClipID != "":
			for ci := range clips {
				if clips[ci].ID == targetClipID {
					pos = ci
					break
				}
			}
		case newIndex != nil:
			pos = *newIndex
			if pos < 0 {
				pos = 0
			}
			if pos > len(clips) {
				pos = len(clips)
			}
		}
		clips = append(clips[:pos], append([]DSLClip{clip}, clips[pos:]...)...)
		dsl.Tracks[ti].Clips = clips
		return nil
	}
	return fmt.Errorf("clip %s not found", clipID)
}

func firstTrackOfType(dsl *DSLTimeline, typ string) *DSLTrack {
	for ti := range dsl.Tracks {
		if dsl.Tracks[ti].Type == typ {
			return &dsl.Tracks[ti]
		}
	}
	return nil
}

func addCaptionTrack(dsl *DSLTimeline) *DSLTrack {
	if t := firstTrackOfType(dsl, "text"); t != nil {
		return t
	}
	dsl.Tracks = append(dsl.Tracks, DSLTrack{ID: "txt1", Type: "text", Name: "字幕", Clips: []DSLClip{}})
	return &dsl.Tracks[len(dsl.Tracks)-1]
}

func firstVideoTrackForOps(dsl *DSLTimeline) *DSLTrack {
	for ti := range dsl.Tracks {
		if dsl.Tracks[ti].Type == "video" && dsl.Tracks[ti].ID == "v1-main" {
			return &dsl.Tracks[ti]
		}
	}
	return firstTrackOfType(dsl, "video")
}

// normalizeVideoTracks 主视频轨按片段时长顺序紧凑排列，画中画等叠加轨保持原有绝对时间位置不变。
func normalizeVideoTracks(dsl *DSLTimeline) {
	maxEnd := 0.0
	main := firstVideoTrackForOps(dsl)
	for ti := range dsl.Tracks {
		if dsl.Tracks[ti].Type != "video" {
			continue
		}
		isMain := (main != nil && dsl.Tracks[ti].ID == main.ID)
		start := 0.0
		for ci := range dsl.Tracks[ti].Clips {
			clip := &dsl.Tracks[ti].Clips[ci]
			dur := clip.End - clip.Start
			if dur <= 0 {
				dur = 1
			}
			if isMain {
				clip.Start = start
				clip.End = start + dur
				start += dur
			}
			if clip.End > maxEnd {
				maxEnd = clip.End
			}
		}
	}
	if maxEnd > 0 {
		dsl.Duration = maxEnd
	}
}
