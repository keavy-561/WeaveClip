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
