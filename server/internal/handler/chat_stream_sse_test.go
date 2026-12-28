package handler

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weaveclip/server/internal/ai"
	"github.com/weaveclip/server/internal/repository"
	"github.com/weaveclip/server/internal/service"
)

type handlerStreamLLM struct{}

func (h *handlerStreamLLM) Complete(ctx context.Context, system string, messages []ai.Message) (string, error) {
	return `{"message":"我已将片段调慢到0.8倍。","operations":[{"type":"change_speed","clipId":"c1","speed":0.8}]}`, nil
}

func (h *handlerStreamLLM) CompleteStream(ctx context.Context, system string, messages []ai.Message, onDelta func(string) error) (string, error) {
	// 模拟 LLM 边生成 JSON 边吐出 message 子串
	parts := []string{`{"mess`, `age":"我已将`, `片段调慢`, `到0.8`, `倍。",`, `"operations":[{"type":"change_speed","clipId":"c1","speed":0.8}]}`}
	var full strings.Builder
	for _, p := range parts {
		full.WriteString(p)
		if err := onDelta(p); err != nil {
			return "", err
		}
	}
	return full.String(), nil
}

func TestChatSSEStreamsRealModelTokensNotSlicedNonStream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	projSvc := service.NewProjectService(repository.NewMockProjectRepo())
	timelineSvc := service.NewTimelineService(repository.NewMockTimelineRepo(), projSvc)
	seed := []byte(`{"version":"1.0","fps":30,"duration":10,"tracks":[{"id":"v1-main","type":"video","clips":[{"id":"c1","assetId":"1","type":"video","start":0,"end":6}]}]}`)
	_, err := timelineSvc.SaveInternal(1, seed, "seed")
	require.NoError(t, err)

	chatSvc := service.NewChatService(projSvc, repository.NewMockAssetRepo(nil), timelineSvc, repository.NewMockEditRepo(), &handlerStreamLLM{})
	h := NewChatHandler(chatSvc)

	r := gin.New()
	r.POST("/api/projects/:id/chat", func(c *gin.Context) {
		// MockAuth 写入 userId=1
		c.Set("user_id", uint(1))
		c.Next()
	}, h.Chat)

	srv := httptest.NewServer(r)
	defer srv.Close()

	body := bytes.NewBufferString(`{"message":"放慢一点","dryRun":true}`)
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/projects/1/chat", body)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Contains(t, resp.Header.Get("Content-Type"), "text/event-stream")

	var eventNames []string
	var deltas []string
	var resultMsg string
	sc := bufio.NewScanner(resp.Body)
	curEvent := ""
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "event:") {
			curEvent = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		} else if strings.HasPrefix(line, "data:") {
			var payload map[string]any
			require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &payload))
			switch curEvent {
			case "delta":
				s, _ := payload["content"].(string)
				deltas = append(deltas, s)
			case "result":
				resultMsg, _ = payload["message"].(string)
			}
		}
	}
	_ = eventNames
	require.NoError(t, sc.Err())
	assert.Greater(t, len(deltas), 3, "must emit multiple real incremental deltas")
	assert.Equal(t, "我已将片段调慢到0.8倍。", strings.Join(deltas, ""))
	assert.Equal(t, resultMsg, strings.Join(deltas, ""))
	for _, d := range deltas {
		assert.NotContains(t, d, `"operations"`, "raw JSON operation payloads must never leak into chat text")
	}
}
