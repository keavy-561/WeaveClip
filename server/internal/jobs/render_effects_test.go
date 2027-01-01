package jobs

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weaveclip/server/internal/effects"
	"github.com/weaveclip/server/internal/media"
	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/repository"
	"github.com/weaveclip/server/internal/storage"
)

// stubEffects 记录收到的工程目录并产出假成片（不依赖 node/浏览器）。
type stubEffects struct {
	mu        sync.Mutex
	bundleDir string
	filmHTML  string
	mediaOK   bool
	opts      effects.Options
	progress  []float64
	err       error
}

func (s *stubEffects) Render(_ context.Context, bundleDir, out string, opts effects.Options, onProgress func(float64)) (*effects.Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bundleDir = bundleDir
	s.opts = opts
	if s.err != nil {
		return nil, s.err
	}
	data, err := os.ReadFile(filepath.Join(bundleDir, "film.html"))
	if err == nil {
		s.filmHTML = string(data)
	}
	if _, err := os.Stat(filepath.Join(bundleDir, "assets", "1-a.mp4")); err == nil {
		s.mediaOK = true
	}
	if onProgress != nil {
		onProgress(0.5)
		s.progress = append(s.progress, 0.5)
	}
	if err := os.WriteFile(out, []byte("fake-mp4-bytes"), 0o644); err != nil {
		return nil, err
	}
	return &effects.Result{Out: out, Seconds: 2.5, Notes: []string{"openfilm: 1 worker · libx264"}}, nil
}

const effectsTestDSL = `{"version":"1.0","fps":30,"duration":4,"canvas":{"width":1280,"height":720},
"tracks":[
 {"id":"v1","type":"video","clips":[{"id":"c1","assetId":"1","type":"video","start":0,"end":4,"params":{"denoise":true}}]},
 {"id":"t1","type":"text","clips":[{"id":"cap1","type":"text","start":0,"end":2,"text":"你好","style":{"animation":"pop"}}]}
]}`

func setupEffectsJob(t *testing.T, runner EffectsRunner) (RenderDeps, *model.Render, repository.RenderRepository) {
	t.Helper()
	store, err := storage.NewLocalDiskStorage(filepath.Join(t.TempDir(), "objects"), "")
	require.NoError(t, err)
	require.NoError(t, store.Put(context.Background(), "projects/1/1/a.mp4", strings.NewReader("video-bytes"), 11, "video/mp4"))
	renders := repository.NewMockRenderRepo()
	row := &model.Render{ProjectID: 1, Format: "mp4", Resolution: "1280x720", FPS: 30, Mode: "effects", Status: "queued"}
	require.NoError(t, renders.Create(row))
	deps := RenderDeps{
		Renders: renders,
		Store:   store,
		Tools:   media.Tools{},
		ToolsOK: true, // effects 分支不使用 Go 侧 ffmpeg 工具；OpenFilm 自带编码管线
		Effects: runner,
	}
	return deps, row, renders
}

func effectsPayload(t *testing.T, renderID uint, resolution string) []byte {
	t.Helper()
	p := map[string]any{
		"renderId": renderID, "projectId": 1, "timelineVersion": 1,
		"resolution": resolution, "fps": 30, "format": "mp4", "quality": "high", "mode": "effects",
		"timelineJson": json.RawMessage(effectsTestDSL),
		"assetKeys":    map[string]string{"1": "projects/1/1/a.mp4"},
	}
	b, err := json.Marshal(p)
	require.NoError(t, err)
	return b
}

func TestHandleRender_EffectsMode(t *testing.T) {
	stub := &stubEffects{}
	deps, row, renders := setupEffectsJob(t, stub)
	var finals []map[string]any
	deps.NotifyFinal = func(_ string, payload any) {
		if m, ok := payload.(map[string]any); ok {
			finals = append(finals, m)
		}
	}
	var progress []int
	deps.Notify = func(_ string, payload any) {
		if m, ok := payload.(map[string]any); ok && m["type"] == "progress" {
			progress = append(progress, m["progress"].(int))
		}
	}

	err := deps.handleRender(context.Background(), effectsPayload(t, row.ID, "1280x720"))
	require.NoError(t, err)

	// 工程目录：film.html + 媒体本体
	assert.Contains(t, stub.filmHTML, `<meta name="viewport" content="width=1280, height=720">`)
	assert.Contains(t, stub.filmHTML, `src="assets/1-a.mp4#t=`)
	assert.True(t, stub.mediaOK, "asset bytes must be copied into the bundle")
	assert.InDelta(t, 1.0, stub.opts.Scale, 1e-9)
	assert.InDelta(t, -14.0, stub.opts.Loudness, 1e-9)
	assert.Equal(t, 30, stub.opts.FPS)
	assert.NotEmpty(t, stub.progress)

	got, err := renders.Get(row.ID)
	require.NoError(t, err)
	assert.Equal(t, "completed", got.Status)
	assert.Equal(t, 100, got.Progress)
	assert.Equal(t, "effects", got.Mode)
	assert.NotEmpty(t, got.DownloadURL)
	assert.Equal(t, int64(len("fake-mp4-bytes")), got.FileSize)

	// 告警逐条落库：快速模式独有参数 + 字幕动画 + 画质档位说明 + OpenFilm 提示
	var warnings []string
	require.NoError(t, json.Unmarshal(got.Warnings, &warnings))
	joined := strings.Join(warnings, "\n")
	assert.Contains(t, joined, "audio denoise is a fast-mode")
	assert.Contains(t, joined, `animation "pop" is a fast-mode`)
	assert.Contains(t, joined, `quality preset "high" applies to the fast`)
	assert.Contains(t, joined, "openfilm: 1 worker")

	require.NotEmpty(t, finals)
	last := finals[len(finals)-1]
	assert.Equal(t, "completed", last["type"])
	assert.Equal(t, "effects", last["mode"])
	assert.NotEmpty(t, last["warnings"])
}

func TestHandleRender_EffectsAspectMismatchWarning(t *testing.T) {
	stub := &stubEffects{}
	deps, row, renders := setupEffectsJob(t, stub)
	// 请求竖屏 1080x1920，但时间线画布是横屏 1280x720
	err := deps.handleRender(context.Background(), effectsPayload(t, row.ID, "1080x1920"))
	require.NoError(t, err)
	got, _ := renders.Get(row.ID)
	var warnings []string
	require.NoError(t, json.Unmarshal(got.Warnings, &warnings))
	assert.Contains(t, strings.Join(warnings, "\n"), "differs from the timeline canvas aspect")
	// scale 按宽计算：1080/1280
	assert.InDelta(t, 1080.0/1280.0, stub.opts.Scale, 1e-9)
}

func TestHandleRender_EffectsUnavailableFailsLoudly(t *testing.T) {
	deps, row, renders := setupEffectsJob(t, nil)
	err := deps.handleRender(context.Background(), effectsPayload(t, row.ID, "1280x720"))
	require.Error(t, err)
	got, _ := renders.Get(row.ID)
	assert.Equal(t, "failed", got.Status)
	assert.Contains(t, got.Error, "effects renderer not available")
	assert.Contains(t, got.Error, "fast mode")
}

func TestHandleRender_EffectsRunnerError(t *testing.T) {
	stub := &stubEffects{err: assert.AnError}
	deps, row, renders := setupEffectsJob(t, stub)
	err := deps.handleRender(context.Background(), effectsPayload(t, row.ID, "1280x720"))
	require.Error(t, err)
	got, _ := renders.Get(row.ID)
	assert.Equal(t, "failed", got.Status)
	assert.Contains(t, got.Error, "effects render")
}
