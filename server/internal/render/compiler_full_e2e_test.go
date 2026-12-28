package render

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weaveclip/server/internal/ai"
)

func runCompileAndRender(t *testing.T, rawDSL string, files map[string]string, audioMap map[string]bool, opt Options) (*Plan, string) {
	t.Helper()
	ff := opt.FFmpegPath
	if ff == "" {
		var err error
		ff, err = exec.LookPath("ffmpeg")
		require.NoError(t, err)
	}
	var dsl ai.DSLTimeline
	require.NoError(t, json.Unmarshal([]byte(rawDSL), &dsl))
	require.NoError(t, dsl.Validate())
	if opt.WorkDir == "" {
		opt.WorkDir = t.TempDir()
	}
	if opt.Output == "" {
		opt.Output = filepath.Join(opt.WorkDir, "out"+func() string {
			m := map[string]string{"webm": ".webm", "mov": ".mov"}
			if e, ok := m[opt.Format]; ok {
				return e
			}
			return ".mp4"
		}())
	}
	opt.FFmpegPath = ff
	opt.AssetAudio = audioMap
	plan, err := Compile(&dsl, files, opt)
	require.NoError(t, err)
	if plan.Subtitles != "" && plan.SubtitleFile != "" {
		require.NoError(t, os.WriteFile(plan.SubtitleFile, []byte(plan.Subtitles), 0o644))
	}
	cmd := exec.Command(ff, plan.Steps[0].Args[1:]...)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "ffmpeg failed:\n%s", tailStr(string(out), 4000))
	return plan, opt.Output
}

func tailStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

func probeJSON(t *testing.T, path string) string {
	t.Helper()
	ffprobe, err := exec.LookPath("ffprobe")
	require.NoError(t, err)
	out, err := exec.Command(ffprobe, "-v", "quiet", "-print_format", "json", "-show_format", "-show_streams", path).CombinedOutput()
	require.NoError(t, err)
	return string(out)
}

// TestFullRender_PiPImageTransitionAudioSubtitles 验证画中画叠加、图片片段、转场、原声+配乐混音与带样式 ASS 字幕。
func TestFullRender_PiPImageTransitionAudioSubtitles(t *testing.T) {
	if os.Getenv("WEAVECLIP_FFMPEG_E2E") != "1" {
		t.Skip("set WEAVECLIP_FFMPEG_E2E=1 to run real ffmpeg e2e tests")
	}
	ff, _ := exec.LookPath("ffmpeg")
	dir := t.TempDir()
	v1 := filepath.Join(dir, "main1.mp4")
	v2 := filepath.Join(dir, "main2.mp4")
	pip := filepath.Join(dir, "pip.mp4")
	img := filepath.Join(dir, "still.jpg")
	bgm := filepath.Join(dir, "bgm.mp3")

	require.NoError(t, exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "testsrc=duration=3:size=640x360:rate=30", "-f", "lavfi", "-i", "sine=frequency=440:duration=3", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", v1).Run())
	require.NoError(t, exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "color=c=red:duration=3:size=640x360:rate=30", "-f", "lavfi", "-i", "sine=frequency=330:duration=3", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", v2).Run())
	require.NoError(t, exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "color=c=yellow:duration=2:size=320x180:rate=30", "-c:v", "libx264", "-pix_fmt", "yuv420p", pip).Run())
	require.NoError(t, exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "color=c=green:s=640x360", "-frames:v", "1", img).Run())
	require.NoError(t, exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "sine=frequency=220:duration=1", "-c:a", "libmp3lame", bgm).Run())

	raw := `{"version":"1.0","fps":30,"duration":5.5,"canvas":{"width":640,"height":360},"tracks":[
	  {"id":"t1-caption","type":"text","clips":[{"id":"cap1","type":"text","start":0,"end":2.5,"text":"你好，织影字幕！","style":{"size":28,"color":"#2DD4BF","position":"top"}}]},
	  {"id":"v2-pip","type":"video","clips":[{"id":"p1","assetId":"3","type":"video","start":0.5,"end":2.5,"trimIn":0,"params":{"rotate":8,"opacity":90}}]},
	  {"id":"v1-main","type":"video","clips":[
	    {"id":"c1","assetId":"1","type":"video","start":0,"end":2.5,"trimIn":0,"trimOut":2.5,"speed":1,"transition":"fade","params":{"denoise":true,"pitch":true}},
	    {"id":"c2","assetId":"2","type":"video","start":2.5,"end":4.5,"trimIn":0,"trimOut":2,"speed":1},
	    {"id":"img1","assetId":"4","type":"image","start":4.5,"end":5.5}
	  ]},
	  {"id":"a1-music","type":"audio","clips":[{"id":"m1","assetId":"5","type":"audio","start":0,"end":5.5,"volume":0.3}]}
	]}`

	plan, outFile := runCompileAndRender(t, raw, map[string]string{"1": v1, "2": v2, "3": pip, "4": img, "5": bgm},
		map[string]bool{"1": true, "2": true, "3": false, "5": true},
		Options{Width: 640, Height: 360, FPS: 30, WorkDir: dir, Quality: "high"})
	assert.Equal(t, ".mp4", plan.Extension)
	assert.Contains(t, plan.Subtitles, "Dialogue:")
	assert.Contains(t, strings.ToLower(plan.Subtitles), "&hbfd42d&") // #2DD4BF -> BGR 40 D4 2D

	info := probeJSON(t, outFile)
	assert.Contains(t, info, `"codec_name": "h264"`)
	assert.Contains(t, info, `"codec_type": "audio"`)
	assert.Contains(t, info, `"codec_name": "aac"`)
}

// TestFullRender_FormatsAndCutout 验证 MOV、WebM 封装以及色度抠像与变速非保持音调。
func TestFullRender_FormatsAndCutout(t *testing.T) {
	if os.Getenv("WEAVECLIP_FFMPEG_E2E") != "1" {
		t.Skip("set WEAVECLIP_FFMPEG_E2E=1 to run real ffmpeg e2e tests")
	}
	ff, _ := exec.LookPath("ffmpeg")
	dir := t.TempDir()
	v1 := filepath.Join(dir, "green.mp4")
	pip := filepath.Join(dir, "greenscreen.mp4")
	require.NoError(t, exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "testsrc=duration=3:size=640x360:rate=24", "-c:v", "libx264", "-pix_fmt", "yuv420p", v1).Run())
	require.NoError(t, exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "color=c=0x00FF00:s=320x180:d=2:r=24", "-vf", "drawbox=x=80:y=40:w=160:h=100:color=blue:t=fill", "-c:v", "libx264", "-pix_fmt", "yuv420p", pip).Run())

	raw := `{"version":"1.0","fps":24,"duration":2.5,"canvas":{"width":640,"height":360},"tracks":[
	  {"id":"v2-pip","type":"video","clips":[{"id":"p1","assetId":"2","type":"video","start":0,"end":2,"trimIn":0,"params":{"cutout":true}}]},
	  {"id":"v1-main","type":"video","clips":[{"id":"c1","assetId":"1","type":"video","start":0,"end":2.5,"trimIn":0,"trimOut":3,"speed":1.2,"params":{"pitch":false}}]}
	]}`

	for _, format := range []string{"mov", "webm"} {
		t.Run(format, func(t *testing.T) {
			_, outFile := runCompileAndRender(t, raw, map[string]string{"1": v1, "2": pip},
				map[string]bool{"1": false, "2": false},
				Options{Width: 640, Height: 360, FPS: 24, WorkDir: dir, Format: format})
			info := probeJSON(t, outFile)
			assert.NotEmpty(t, info, fmt.Sprintf("%s output must exist", format))
			assert.True(t, strings.Contains(info, "duration"), "probe must contain duration")
			if format == "webm" {
				assert.Contains(t, info, "vp9")
			}
		})
	}
}
