package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weaveclip/server/internal/queue"
	"github.com/weaveclip/server/internal/repository"
)

func setupRenderMode(t *testing.T) (*RenderService, *queue.Queue, chan map[string]any) {
	t.Helper()
	projSvc := NewProjectService(repository.NewMockProjectRepo())
	tlSvc := NewTimelineService(repository.NewMockTimelineRepo(), projSvc)
	_, err := tlSvc.Save(1, 1, []byte(`{"version":"1.0","fps":30,"duration":4,"tracks":[{"id":"v1","type":"video","clips":[{"id":"c1","assetId":"1","type":"video","start":0,"end":4}]}]}`), "test")
	require.NoError(t, err)
	q := queue.New("")
	payloads := make(chan map[string]any, 4)
	q.Register(queue.TypeRender, func(_ context.Context, payload []byte) error {
		var m map[string]any
		_ = json.Unmarshal(payload, &m)
		payloads <- m
		return nil
	})
	svc := NewRenderService(repository.NewMockRenderRepo(), projSvc, tlSvc, repository.NewMockAssetRepo(nil), q)
	return svc, q, payloads
}

func TestNormalizeRenderMode(t *testing.T) {
	for _, in := range []string{"", "fast", "FAST", " fast "} {
		m, err := NormalizeRenderMode(in)
		require.NoError(t, err)
		assert.Equal(t, "fast", m)
	}
	m, err := NormalizeRenderMode("effects")
	require.NoError(t, err)
	assert.Equal(t, "effects", m)
	_, err = NormalizeRenderMode("turbo")
	assert.ErrorIs(t, err, ErrUnsupportedRenderMode)
}

func TestStartRender_ModeValidationAndPayload(t *testing.T) {
	svc, _, payloads := setupRenderMode(t)

	_, err := svc.StartRender(1, 1, "mp4", "720p", 30, "mid", "turbo")
	assert.ErrorIs(t, err, ErrUnsupportedRenderMode)

	// 默认 fast
	row, err := svc.StartRender(1, 1, "mp4", "720p", 30, "mid", "")
	require.NoError(t, err)
	assert.Equal(t, "fast", row.Mode)
	select {
	case p := <-payloads:
		assert.Equal(t, "fast", p["mode"])
	case <-time.After(3 * time.Second):
		t.Fatal("render payload not enqueued")
	}

	// effects：未注入预检时直接入队（worker 兜底）
	row, err = svc.StartRender(1, 1, "mp4", "720p", 30, "high", "effects")
	require.NoError(t, err)
	assert.Equal(t, "effects", row.Mode)
	select {
	case p := <-payloads:
		assert.Equal(t, "effects", p["mode"])
	case <-time.After(3 * time.Second):
		t.Fatal("render payload not enqueued")
	}
}

func TestStartRender_EffectsPrecheck(t *testing.T) {
	svc, _, payloads := setupRenderMode(t)
	svc.SetEffectsAvailability(func(context.Context) (bool, string) {
		return false, "chromium-headless-shell not installed"
	})
	_, err := svc.StartRender(1, 1, "mp4", "720p", 30, "mid", "effects")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrEffectsUnavailable))
	assert.Contains(t, err.Error(), "chromium-headless-shell")
	// fast 不受预检影响
	row, err := svc.StartRender(1, 1, "mp4", "720p", 30, "mid", "fast")
	require.NoError(t, err)
	assert.Equal(t, "fast", row.Mode)
	<-payloads

	svc.SetEffectsAvailability(func(context.Context) (bool, string) { return true, "" })
	row, err = svc.StartRender(1, 1, "mp4", "720p", 30, "mid", "effects")
	require.NoError(t, err)
	assert.Equal(t, "effects", row.Mode)
	<-payloads
}
