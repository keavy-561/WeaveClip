package render

import (
	"fmt"
	"strings"

	"github.com/weaveclip/server/internal/ai"
)

// FastModeWarnings 快速模式（Go + FFmpeg）能力边界告警（工单 WO17）：
// 编译器会静默忽略/近似的 DSL 特性逐条报告，不静默丢弃。
// 与 compiler.go 的实际行为一一对应：
//   - normalizeTransition 返回空 → 硬切（白名单外的转场名）
//   - classifyAnim 返回 animKindNone → 动画被忽略（无法识别的 animIn/animOut）
//   - clipEffectFilters 返回空 → 特效被忽略（未知 effectType）
//   - ASS 字幕动画仅支持 fadein/pop/typewriter，其余忽略
func FastModeWarnings(dsl *ai.DSLTimeline) []string {
	if dsl == nil {
		return nil
	}
	var warnings []string
	hardCut := map[string]bool{"": true, "none": true, "cut": true, "硬切": true, "硬切卡点": true}
	noAnim := map[string]bool{"": true, "none": true, "无": true}
	knownEffect := map[string]bool{"": true, "none": true, "vivid": true, "mono": true, "vintage": true}
	knownTextAnim := map[string]bool{"": true, "none": true, "fadein": true, "pop": true, "typewriter": true}
	for ti := range dsl.Tracks {
		track := &dsl.Tracks[ti]
		for ci := range track.Clips {
			clip := &track.Clips[ci]
			if track.Type == "video" || track.Type == "image" {
				raw := strings.TrimSpace(clip.Transition)
				if !hardCut[strings.ToLower(raw)] && normalizeTransition(raw) == "" {
					warnings = append(warnings, fmt.Sprintf(
						"clip %q: transition %q is not supported by the fast (FFmpeg) pipeline; rendered as a hard cut", clip.ID, raw))
				}
				for _, key := range []string{"animIn", "animOut"} {
					v := strings.TrimSpace(clip.ParamString(key, ""))
					if !noAnim[strings.ToLower(v)] && classifyAnim(v) == animKindNone {
						warnings = append(warnings, fmt.Sprintf(
							"clip %q: %s %q is not a recognized animation in the fast (FFmpeg) pipeline; ignored (use fade/rise/zoom, or switch to effects mode)", clip.ID, key, v))
					}
				}
				et := strings.ToLower(strings.TrimSpace(clip.EffectType))
				if !knownEffect[et] {
					warnings = append(warnings, fmt.Sprintf(
						"clip %q: effectType %q is not supported by the fast (FFmpeg) pipeline; ignored", clip.ID, clip.EffectType))
				}
			}
			if track.Type == "text" {
				if v, ok := clip.Style["animation"].(string); ok {
					a := strings.ToLower(strings.TrimSpace(v))
					if !knownTextAnim[a] {
						warnings = append(warnings, fmt.Sprintf(
							"caption %q: animation %q is not supported by the fast (FFmpeg) pipeline; shown without animation", clip.ID, v))
					}
				}
			}
		}
	}
	return warnings
}
