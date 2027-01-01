package render

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/weaveclip/server/internal/ai"
)

// buildScaleTimeline 生成 120 个主轨片段 + 6 个画中画片段 + 20 条字幕 + 1 条背景音乐的大时间轴。
func buildScaleTimeline() *ai.DSLTimeline {
	const mainClips = 120
	const pipClips = 6
	const captions = 20
	const clipDur = 0.5
	total := float64(mainClips) * clipDur

	dsl := &ai.DSLTimeline{
		Version:  "1.0",
		FPS:      30,
		Duration: total,
		Canvas:   ai.DSLCanvas{Width: 1920, Height: 1080},
	}
	main := ai.DSLTrack{ID: "v1-main", Type: "video", Name: "主轨"}
	for i := 0; i < mainClips; i++ {
		start := float64(i) * clipDur
		main.Clips = append(main.Clips, ai.DSLClip{
			ID:      fmt.Sprintf("c%d", i+1),
			AssetID: strconv.Itoa(i + 1),
			Type:    "video",
			Start:   start,
			End:     start + clipDur,
		})
	}
	pip := ai.DSLTrack{ID: "v2-pip", Type: "video", Name: "画中画"}
	for i := 0; i < pipClips; i++ {
		start := float64(i) * 8
		pip.Clips = append(pip.Clips, ai.DSLClip{
			ID:      fmt.Sprintf("p%d", i+1),
			AssetID: strconv.Itoa(200 + i + 1),
			Type:    "video",
			Start:   start,
			End:     start + 2,
			Params:  map[string]any{"opacity": 85},
		})
	}
	texts := ai.DSLTrack{ID: "t1-caption", Type: "text", Name: "字幕"}
	for i := 0; i < captions; i++ {
		start := float64(i) * 3
		texts.Clips = append(texts.Clips, ai.DSLClip{
			ID:    fmt.Sprintf("cap%d", i+1),
			Type:  "text",
			Start: start,
			End:   start + 2,
			Text:  fmt.Sprintf("压测字幕 %d：一百二十个片段的渲染计划", i+1),
			Style: map[string]any{"size": 32, "color": "#FFFFFF", "position": "bottom"},
		})
	}
	vol := 0.4
	audio := ai.DSLTrack{ID: "a1-music", Type: "audio", Name: "背景音乐", Clips: []ai.DSLClip{{
		ID: "m1", AssetID: "300", Type: "audio", Start: 0, End: total, Volume: &vol,
	}}}
	dsl.Tracks = []ai.DSLTrack{texts, pip, main, audio}
	return dsl
}

// TestCompileScaleTimeline120Clips 验证 100+ 片段时间轴可以生成单一 ffmpeg 计划（不实际渲染）。
func TestCompileScaleTimeline120Clips(t *testing.T) {
	dsl := buildScaleTimeline()
	require.NoError(t, dsl.ValidateStructure())
	require.NoError(t, dsl.Validate())

	files := map[string]string{}
	for i := 1; i <= 120; i++ {
		files[strconv.Itoa(i)] = fmt.Sprintf("/assets/main-%d.mp4", i)
	}
	for i := 0; i < 6; i++ {
		files[strconv.Itoa(201+i)] = fmt.Sprintf("/assets/pip-%d.mp4", i)
	}
	files["300"] = "/assets/bgm.mp3"

	start := time.Now()
	plan, err := Compile(dsl, files, Options{WorkDir: "/work", Output: "out.mp4", Width: 1920, Height: 1080})
	elapsed := time.Since(start)
	require.NoError(t, err)
	require.Len(t, plan.Steps, 1, "large timeline should compile into a single ffmpeg step")

	args := plan.Steps[0].Args
	inputCount := 0
	for _, a := range args {
		if a == "-i" {
			inputCount++
		}
	}
	require.GreaterOrEqual(t, inputCount, 121, "expected every main/pip/audio asset as an ffmpeg input")
	require.Contains(t, strings.Join(args, " "), "filter_complex")
	require.NotEmpty(t, plan.Subtitles, "20 captions should produce an ASS subtitle file")
	require.Equal(t, 20, strings.Count(plan.Subtitles, "Dialogue:"), "every caption should become an ASS Dialogue event")
	t.Logf("compiled 120 main + 6 pip + 20 captions + 1 audio in %v (%d inputs)", elapsed, inputCount)
}

// BenchmarkCompileScaleTimeline120Clips 度量 120 片段时间轴的编译耗时与内存分配。
func BenchmarkCompileScaleTimeline120Clips(b *testing.B) {
	dsl := buildScaleTimeline()
	files := map[string]string{}
	for i := 1; i <= 120; i++ {
		files[strconv.Itoa(i)] = fmt.Sprintf("/assets/main-%d.mp4", i)
	}
	for i := 0; i < 6; i++ {
		files[strconv.Itoa(201+i)] = fmt.Sprintf("/assets/pip-%d.mp4", i)
	}
	files["300"] = "/assets/bgm.mp3"
	opt := Options{WorkDir: "/work", Output: "out.mp4", Width: 1920, Height: 1080}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Compile(dsl, files, opt); err != nil {
			b.Fatalf("compile: %v", err)
		}
	}
}

// TestFullRender_HundredImageClips 端到端渲染 100 个图片片段（共 10s，160x90@10fps），验证真实 ffmpeg 可执行。
func TestFullRender_HundredImageClips(t *testing.T) {
	if os.Getenv("WEAVECLIP_FFMPEG_E2E") != "1" {
		t.Skip("set WEAVECLIP_FFMPEG_E2E=1 to run real ffmpeg e2e tests")
	}
	ff, err := exec.LookPath("ffmpeg")
	require.NoError(t, err)
	dir := t.TempDir()
	img := filepath.Join(dir, "still.jpg")
	require.NoError(t, exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "color=c=blue:s=160x90", "-frames:v", "1", img).Run())

	const n = 100
	const clipDur = 0.1
	total := n * clipDur
	dsl := &ai.DSLTimeline{Version: "1.0", FPS: 10, Duration: total, Canvas: ai.DSLCanvas{Width: 160, Height: 90}}
	main := ai.DSLTrack{ID: "v1-main", Type: "video"}
	for i := 0; i < n; i++ {
		start := float64(i) * clipDur
		main.Clips = append(main.Clips, ai.DSLClip{
			ID: fmt.Sprintf("img%d", i+1), AssetID: strconv.Itoa(i + 1), Type: "image", Start: start, End: start + clipDur,
		})
	}
	dsl.Tracks = []ai.DSLTrack{main}
	require.NoError(t, dsl.Validate())
	files := map[string]string{}
	audioMap := map[string]bool{}
	for i := 1; i <= n; i++ {
		files[strconv.Itoa(i)] = img
		audioMap[strconv.Itoa(i)] = false
	}
	start := time.Now()
	plan, outFile := runCompileAndRender(t, mustJSON(t, dsl), files, audioMap, Options{Width: 160, Height: 90, FPS: 10, WorkDir: dir})
	t.Logf("rendered 100 image clips in %v", time.Since(start))
	require.Equal(t, ".mp4", plan.Extension)
	info, err := os.Stat(outFile)
	require.NoError(t, err)
	require.Greater(t, info.Size(), int64(1024), "output should not be empty")
	probe := probeJSON(t, outFile)
	require.Contains(t, probe, `"codec_name": "h264"`)
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}
