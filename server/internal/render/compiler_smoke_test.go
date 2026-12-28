package render

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/weaveclip/server/internal/ai"
)

// TestCompileRealFFmpegSmoke 端到端冒烟：需要本机 ffmpeg 且显式设置 WEAVECLIP_FFMPEG_E2E=1 才运行。
func TestCompileRealFFmpegSmoke(t *testing.T) {
	if os.Getenv("WEAVECLIP_FFMPEG_E2E") != "1" {
		t.Skip("set WEAVECLIP_FFMPEG_E2E=1 to run real ffmpeg smoke test")
	}
	ff, err := exec.LookPath("ffmpeg")
	require.NoError(t, err)
	dir := t.TempDir()
	aPath := filepath.Join(dir, "a.mp4")
	bPath := filepath.Join(dir, "b.mp4")
	require.NoError(t, exec.Command(ff, "-hide_banner", "-y", "-f", "lavfi", "-i", "testsrc=duration=2:size=320x240:rate=30", "-f", "lavfi", "-i", "sine=frequency=440:duration=2", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", aPath).Run())
	require.NoError(t, exec.Command(ff, "-hide_banner", "-y", "-f", "lavfi", "-i", "color=c=blue:duration=2:size=320x240:rate=30", "-f", "lavfi", "-i", "sine=frequency=660:duration=2", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", bPath).Run())

	// 无重叠版本（Validate 要求同轨无重叠）
	raw2 := `{"version":"1.0","fps":30,"duration":4,"canvas":{"width":1280,"height":720},"tracks":[
	  {"id":"t1-caption","type":"text","clips":[{"id":"sub1","type":"text","start":0,"end":2,"text":"WeaveClip Test"}]},
	  {"id":"v1-main","type":"video","clips":[
	    {"id":"c1","assetId":"1","type":"video","start":0,"end":2,"trimIn":0,"trimOut":2,"brightness":12,"contrast":-8},
	    {"id":"c2","assetId":"2","type":"video","start":2,"end":4,"trimIn":0,"trimOut":2}
	  ]}
	]}`
	var dsl ai.DSLTimeline
	require.NoError(t, json.Unmarshal([]byte(raw2), &dsl))
	require.NoError(t, dsl.Validate())
	out := filepath.Join(dir, "out.mp4")
	plan, err := Compile(&dsl, map[string]string{"1": aPath, "2": bPath}, Options{Width: 1280, Height: 720, FPS: 30, WorkDir: dir, Output: out, AssetAudio: map[string]bool{"1": true, "2": true}})
	require.NoError(t, err)
	if plan.SubtitleFile != "" {
		require.NoError(t, os.WriteFile(plan.SubtitleFile, []byte(plan.Subtitles), 0o644))
	}
	cmd := exec.Command(plan.Steps[0].Args[0], plan.Steps[0].Args[1:]...)
	outBytes, err := cmd.CombinedOutput()
	require.NoError(t, err, "ffmpeg failed: %s", string(outBytes))
	info, err := os.Stat(out)
	require.NoError(t, err)
	require.Greater(t, info.Size(), int64(1000))
	t.Logf("real MP4 rendered: %d bytes", info.Size())
}
