package render

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/weaveclip/server/internal/ai"
)

func TestFastModeWarnings(t *testing.T) {
	dsl := &ai.DSLTimeline{
		FPS: 30, Duration: 10,
		Tracks: []ai.DSLTrack{
			{ID: "v1", Type: "video", Clips: []ai.DSLClip{
				{ID: "c1", AssetID: "1", Type: "video", Start: 0, End: 4, Transition: "spin-3d",
					Params: map[string]any{"animIn": "bounce", "animOut": "fade"}},
				{ID: "c2", AssetID: "2", Type: "video", Start: 4, End: 8, EffectType: "neon",
					Params: map[string]any{"animIn": "rise"}},
				{ID: "c3", AssetID: "3", Type: "video", Start: 8, End: 10, Transition: "叠化"},
			}},
			{ID: "t1", Type: "text", Clips: []ai.DSLClip{
				{ID: "cap1", Type: "text", Start: 0, End: 2, Text: "hi", Style: map[string]any{"animation": "slide-in"}},
				{ID: "cap2", Type: "text", Start: 2, End: 4, Text: "ok", Style: map[string]any{"animation": "pop"}},
			}},
		},
	}
	w := FastModeWarnings(dsl)
	joined := strings.Join(w, "\n")
	assert.Contains(t, joined, `transition "spin-3d"`)
	assert.Contains(t, joined, `animIn "bounce"`)
	assert.Contains(t, joined, `effectType "neon"`)
	assert.Contains(t, joined, `animation "slide-in"`)
	// 合法值不告警：fade/rise 动画、叠化别名、pop 字幕动画
	assert.NotContains(t, joined, "c3")
	assert.NotContains(t, joined, "cap2")
	assert.NotContains(t, joined, `animOut "fade"`)
	assert.Len(t, w, 4)
	assert.Empty(t, FastModeWarnings(nil))
}
