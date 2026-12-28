package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weaveclip/server/internal/ai"
	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/repository"
	"github.com/weaveclip/server/internal/service"
	"github.com/weaveclip/server/internal/storage"
)

func TestChatHandlerSSEStreamDoesNotPersistOnDryRun(t *testing.T) {
	gin.SetMode(gin.TestMode)
	projSvc := service.NewProjectService(repository.NewMockProjectRepo())
	timelineSvc := service.NewTimelineService(repository.NewMockTimelineRepo(), projSvc)
	raw := []byte(`{"version":"1.0","fps":30,"duration":10,"tracks":[{"id":"t1","type":"video","clips":[]}]}`)
	_, err := timelineSvc.SaveInternal(1, raw, "seed")
	require.NoError(t, err)
	chatSvc := service.NewChatService(projSvc, repository.NewMockAssetRepo(nil), timelineSvc, repository.NewMockEditRepo(), ai.NewMockLLM())
	h := NewChatHandler(chatSvc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body, _ := json.Marshal(ChatRequest{Message: "加一个字幕 夏日海边", DryRun: true, Stream: true})
	c.Request = httptest.NewRequest("POST", "/api/projects/1/chat", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: "1"}}
	c.Set("user_id", uint(1))
	h.Chat(c)

	require.Equal(t, 200, w.Code)
	assert.Contains(t, w.Header().Get("Content-Type"), "text/event-stream")
	text := w.Body.String()
	assert.Contains(t, text, "event: status")
	assert.Contains(t, text, "event: delta")
	assert.Contains(t, text, "event: result")
	assert.Contains(t, text, "event: done")

	// dryRun=true 不新增时间线版本
	latest, err := timelineSvc.GetLatest(1, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, latest.Version)
}

func TestRenderDownloadProxiesCompletedMP4(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store, err := storage.NewLocalDiskStorage(t.TempDir(), "http://localhost:8080")
	require.NoError(t, err)
	content := []byte("fake-mp4-bytes")
	renderRepo := repository.NewMockRenderRepo()
	row := &model.Render{ProjectID: 1, Status: "completed", Format: "mp4"}
	require.NoError(t, renderRepo.Create(row))
	idStr := fmt.Sprintf("%d", row.ID)
	key := fmt.Sprintf("renders/%s.mp4", idStr)
	require.NoError(t, store.Put(context.Background(), key, bytes.NewReader(content), int64(len(content)), "video/mp4"))
	projSvc := service.NewProjectService(repository.NewMockProjectRepo())
	timelineSvc := service.NewTimelineService(repository.NewMockTimelineRepo(), projSvc)
	renderSvc := service.NewRenderService(renderRepo, projSvc, timelineSvc, repository.NewMockAssetRepo(nil), nil)
	h := NewRenderHandler(renderSvc, store)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/renders/"+idStr+"/download", nil)
	c.Params = gin.Params{{Key: "id", Value: idStr}}
	c.Set("user_id", uint(1))
	h.Download(c)

	require.Equal(t, 200, w.Code, w.Body.String())
	assert.Equal(t, "video/mp4", w.Header().Get("Content-Type"))
	assert.True(t, strings.Contains(w.Header().Get("Content-Disposition"), "weaveclip-"+idStr+".mp4"))
	assert.Equal(t, content, w.Body.Bytes())
}

func TestChatHandlerSSEStreamNonDryRunIncludesCommittedTimeline(t *testing.T) {
	gin.SetMode(gin.TestMode)
	projSvc := service.NewProjectService(repository.NewMockProjectRepo())
	timelineSvc := service.NewTimelineService(repository.NewMockTimelineRepo(), projSvc)
	raw := []byte(`{"version":"1.0","fps":30,"duration":10,"tracks":[{"id":"v1-main","type":"video","clips":[{"id":"c1","assetId":"1","type":"video","start":0,"end":5,"trimIn":0,"trimOut":5}]}]}`)
	_, err := timelineSvc.SaveInternal(1, raw, "seed")
	require.NoError(t, err)
	assetRepo := repository.NewMockAssetRepo(nil)
	require.NoError(t, assetRepo.Create(&model.Asset{ID: 1, ProjectID: 1, Type: "video", FileName: "a.mp4", Duration: 10, Status: "ready"}))
	chatSvc := service.NewChatService(projSvc, assetRepo, timelineSvc, repository.NewMockEditRepo(), ai.NewMockLLM())
	h := NewChatHandler(chatSvc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body, _ := json.Marshal(ChatRequest{Message: "加一个字幕 夏日海边", DryRun: false, Stream: true})
	c.Request = httptest.NewRequest("POST", "/api/projects/1/chat", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: "1"}}
	c.Set("user_id", uint(1))
	h.Chat(c)

	require.Equal(t, 200, w.Code)
	text := w.Body.String()
	assert.Contains(t, text, "event: result")
	assert.Contains(t, text, `"timelineJson"`)
	latest, err := timelineSvc.GetLatest(1, 1)
	require.NoError(t, err)
	assert.Equal(t, 2, latest.Version)
}

func TestRenderGetDownloadURLAndProxyUseExactSingleExtensionKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, format := range []string{"mp4", "webm", "mov"} {
		t.Run(format, func(t *testing.T) {
			store, err := storage.NewLocalDiskStorage(t.TempDir(), "http://localhost:8080")
			require.NoError(t, err)
			content := []byte("render-bytes-" + format)
			renderRepo := repository.NewMockRenderRepo()
			row := &model.Render{ProjectID: 1, Status: "completed", Format: format, DownloadURL: "stale"}
			require.NoError(t, renderRepo.Create(row))
			idStr := fmt.Sprintf("%d", row.ID)
			key := fmt.Sprintf("renders/%s.%s", idStr, format)
			require.NoError(t, store.Put(context.Background(), key, bytes.NewReader(content), int64(len(content)), renderMIME(format)))
			projSvc := service.NewProjectService(repository.NewMockProjectRepo())
			timelineSvc := service.NewTimelineService(repository.NewMockTimelineRepo(), projSvc)
			renderSvc := service.NewRenderService(renderRepo, projSvc, timelineSvc, repository.NewMockAssetRepo(nil), nil)
			h := NewRenderHandler(renderSvc, store)

			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("GET", "/api/renders/"+idStr, nil)
			c.Params = gin.Params{{Key: "id", Value: idStr}}
			c.Set("user_id", uint(1))
			h.Get(c)

			require.Equal(t, 200, w.Code, w.Body.String())
			var body map[string]any
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			dlURL, _ := body["downloadUrl"].(string)
			assert.Contains(t, dlURL, key, "downloadUrl must point to renders/<id>.<ext> with single dot")
			assert.NotContains(t, dlURL, ".."+format)
		})
	}
}
