package render

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weaveclip/server/internal/ai"
)

func TestCompileSelectsMainVideoTrackNotPiP(t *testing.T) {
	raw := `{"version":"1.0","fps":30,"duration":10,"canvas":{"width":1920,"height":1080},"tracks":[
	  {"id":"t1-caption","type":"text","clips":[{"id":"s1","type":"text","start":0,"end":2,"text":"hi"}]},
	  {"id":"v2-pip","type":"video","clips":[{"id":"pip1","assetId":"99","type":"video","start":0,"end":2}]},
	  {"id":"v1-main","type":"video","clips":[
	    {"id":"c1","assetId":"1","type":"video","start":0,"end":6},
	    {"id":"c2","assetId":"2","type":"video","start":6,"end":10}
	  ]}
	]}`
	var dsl ai.DSLTimeline
	require.NoError(t, json.Unmarshal([]byte(raw), &dsl))
	plan, err := Compile(&dsl, map[string]string{"1": "/tmp/a.mp4", "2": "/tmp/b.mp4", "99": "/tmp/pip.mp4"}, Options{WorkDir: "/work", Output: "out.mp4", Width: 1920, Height: 1080, AssetAudio: map[string]bool{"1": true, "2": true, "99": false}})
	require.NoError(t, err)
	joined := strings.Join(plan.Steps[0].Args, " ")
	assert.Contains(t, joined, "/tmp/a.mp4")
	assert.Contains(t, joined, "/tmp/b.mp4")
	assert.Contains(t, joined, "/tmp/pip.mp4", "PiP asset is composited as overlay rather than dropped")
	assert.Contains(t, joined, "overlay=", "PiP overlay filter must be present")
	assert.Contains(t, joined, "[0:v]", "main track clips must map to primary input")
}

func TestBuildEqFilterConvertsPercentageToFFmpegRange(t *testing.T) {
	b, c := 12.0, -8.0
	got := buildEqFilter(&b, &c)
	assert.Contains(t, got, "brightness=0.120")
	assert.Contains(t, got, "contrast=0.920")
	b2 := 0.1
	assert.Contains(t, buildEqFilter(&b2, nil), "brightness=0.100")
}

func compileOne(t *testing.T, raw string) string {
	t.Helper()
	var dsl ai.DSLTimeline
	require.NoError(t, json.Unmarshal([]byte(raw), &dsl))
	plan, err := Compile(&dsl, map[string]string{"1": "/tmp/a.mp4"}, Options{WorkDir: "/work", Output: "out.mp4", Width: 1920, Height: 1080})
	require.NoError(t, err)
	return strings.Join(plan.Steps[0].Args, " ")
}

func TestCompileMainTrackOpacityRendersOnCanvas(t *testing.T) {
	raw := `{"version":"1.0","fps":30,"duration":4,"canvas":{"width":1920,"height":1080},"tracks":[
	  {"id":"v1-main","type":"video","clips":[{"id":"c1","assetId":"1","type":"video","start":0,"end":4,"params":{"opacity":50}}]}
	]}`
	joined := compileOne(t, raw)
	assert.Contains(t, joined, "colorchannelmixer=aa=0.500", "main track opacity must be rendered")
	assert.Contains(t, joined, "overlay=", "main track opacity relies on the canvas overlay path")
}

func TestCompileMainTrackCutoutRendersOnCanvas(t *testing.T) {
	raw := `{"version":"1.0","fps":30,"duration":4,"canvas":{"width":1920,"height":1080},"tracks":[
	  {"id":"v1-main","type":"video","clips":[{"id":"c1","assetId":"1","type":"video","start":0,"end":4,"params":{"cutout":true,"cutoutColor":"00FF00"}}]}
	]}`
	joined := compileOne(t, raw)
	assert.Contains(t, joined, "chromakey=0x00FF00", "main track chroma key must be rendered")
	assert.Contains(t, joined, "overlay=")
}

func TestCompileAnimRiseUsesOverlayMotion(t *testing.T) {
	raw := `{"version":"1.0","fps":30,"duration":4,"canvas":{"width":1920,"height":1080},"tracks":[
	  {"id":"v1-main","type":"video","clips":[{"id":"c1","assetId":"1","type":"video","start":0,"end":4,"params":{"animIn":"上浮"}}]}
	]}`
	joined := compileOne(t, raw)
	assert.Contains(t, joined, "overlay=", "rise animation needs canvas overlay")
	assert.Contains(t, joined, "1-min(t/0.350,1)", "entrance rise should translate the layer upwards over time")
	assert.Contains(t, joined, "alpha=1", "rise also fades in")
	assert.NotContains(t, joined, "zoompan")
}

func TestCompileAnimZoomUsesDynamicScale(t *testing.T) {
	raw := `{"version":"1.0","fps":30,"duration":4,"canvas":{"width":1920,"height":1080},"tracks":[
	  {"id":"v1-main","type":"video","clips":[{"id":"c1","assetId":"1","type":"video","start":0,"end":4,"params":{"animIn":"渐显放大"}}]}
	]}`
	joined := compileOne(t, raw)
	assert.Contains(t, joined, "eval=frame", "zoom animation needs per-frame scaling")
	assert.Contains(t, joined, "0.88+0.12*min(t/0.350,1)", "entrance zoom grows from 88% to 100%")
	assert.Contains(t, joined, "overlay=")
}

func TestCompileAnimFadeKeepsFadeFilterOnPlainMainTrack(t *testing.T) {
	raw := `{"version":"1.0","fps":30,"duration":4,"canvas":{"width":1920,"height":1080},"tracks":[
	  {"id":"v1-main","type":"video","clips":[{"id":"c1","assetId":"1","type":"video","start":0,"end":4,"params":{"animIn":"淡入淡出","animOut":"Fade"}}]}
	]}`
	joined := compileOne(t, raw)
	assert.Contains(t, joined, "fade=t=in:st=0:d=0.350")
	assert.Contains(t, joined, "fade=t=out:st=3.650:d=0.350")
	assert.NotContains(t, joined, "colorchannelmixer", "plain fade must not force the canvas overlay path")
}

func TestCompileEffectTypeMapsToFFmpegFilters(t *testing.T) {
	mk := func(effect string) string {
		return `{"version":"1.0","fps":30,"duration":4,"canvas":{"width":1920,"height":1080},"tracks":[
		  {"id":"v1-main","type":"video","clips":[{"id":"c1","assetId":"1","type":"video","start":0,"end":4,"effectType":"` + effect + `"}]}]}`
	}
	assert.Contains(t, compileOne(t, mk("vivid")), "eq=saturation=1.4")
	assert.Contains(t, compileOne(t, mk("mono")), "hue=s=0")
	assert.Contains(t, compileOne(t, mk("vintage")), "colorchannelmixer=rr=0.393:rg=0.769:rb=0.189")
	assert.NotContains(t, compileOne(t, mk("none")), "saturation=1.4")
	assert.NotContains(t, compileOne(t, mk("unknown-fx")), "saturation=1.4")
}

func TestASSCaptionAnimations(t *testing.T) {
	fade := ASS([]Caption{{Start: 0, End: 2, Text: "你好", Animation: "fadeIn"}}, 1920, 1080)
	assert.Contains(t, fade, "\\fad(250,0)", "fadeIn should emit ASS fade-in tag")

	pop := ASS([]Caption{{Start: 0, End: 2, Text: "你好", Animation: "pop"}}, 1920, 1080)
	assert.Contains(t, pop, "\\fscx0\\fscy0", "pop should start from zero scale")

	tw := ASS([]Caption{{Start: 1, End: 2, Text: "一二三", Animation: "typewriter"}}, 1920, 1080)
	lines := strings.Split(tw, "\n")
	var dialogues []string
	for _, l := range lines {
		if strings.HasPrefix(l, "Dialogue:") {
			dialogues = append(dialogues, l)
		}
	}
	require.Len(t, dialogues, 3, "typewriter splits into one event per character")
	assert.True(t, strings.HasSuffix(dialogues[0], "一"))
	assert.True(t, strings.HasSuffix(dialogues[1], "一二"))
	assert.True(t, strings.HasSuffix(dialogues[2], "一二三"))

	plain := ASS([]Caption{{Start: 0, End: 2, Text: "你好"}}, 1920, 1080)
	assert.Equal(t, 1, strings.Count(plain, "Dialogue:"))
	assert.NotContains(t, plain, "\\fad(")
}

func TestCollectCaptionsReadsAnimationStyle(t *testing.T) {
	raw := `{"version":"1.0","fps":30,"duration":4,"canvas":{"width":1920,"height":1080},"tracks":[
	  {"id":"t1-caption","type":"text","clips":[{"id":"cap1","type":"text","start":0,"end":2,"text":"hi","style":{"animation":"typewriter","size":48}}]}]}`
	var dsl ai.DSLTimeline
	require.NoError(t, json.Unmarshal([]byte(raw), &dsl))
	caps := collectCaptions(&dsl)
	require.Len(t, caps, 1)
	assert.Equal(t, "typewriter", caps[0].Animation)
}
