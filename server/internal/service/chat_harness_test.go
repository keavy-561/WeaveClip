package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weaveclip/server/internal/ai"
	"github.com/weaveclip/server/internal/harness"
	"github.com/weaveclip/server/internal/repository"
)

// scriptedHarnessLLM 按脚本返回：第 1 轮先查看时间线，第 2 轮提交操作，第 3 轮给出最终回复。
type scriptedHarnessLLM struct {
	responses []*harness.Message
	texts     []string
	toolsSeen [][]string
}

func (s *scriptedHarnessLLM) Stream(_ context.Context, req harness.Request, onText func(string)) (*harness.Message, error) {
	names := []string{}
	for _, t := range req.Tools {
		names = append(names, t.Name)
	}
	s.toolsSeen = append(s.toolsSeen, names)
	i := len(s.toolsSeen) - 1
	if i >= len(s.responses) {
		return nil, assert.AnError
	}
	if onText != nil && i < len(s.texts) && s.texts[i] != "" {
		onText(s.texts[i])
	}
	return s.responses[i], nil
}
func (s *scriptedHarnessLLM) CompleteText(context.Context, string, string) (string, error) {
	return "", nil
}
func (s *scriptedHarnessLLM) Name() string { return "scripted-harness" }

func TestChatServiceWithAgent_AppliesOperationsThroughTools(t *testing.T) {
	projSvc := NewProjectService(repository.NewMockProjectRepo())
	timelineSvc := NewTimelineService(repository.NewMockTimelineRepo(), projSvc)
	seed := []byte(`{"version":"1.0","fps":30,"duration":10,"tracks":[{"id":"v1-main","type":"video","clips":[{"id":"c1","assetId":"1","type":"video","start":0,"end":6}]}]}`)
	_, err := timelineSvc.SaveInternal(1, seed, "seed")
	require.NoError(t, err)

	llm := &scriptedHarnessLLM{
		responses: []*harness.Message{
			{Role: harness.RoleAssistant, ToolCalls: []harness.ToolCall{{ID: "t1", Name: "timeline_get"}}},
			{Role: harness.RoleAssistant, ToolCalls: []harness.ToolCall{{ID: "t2", Name: "timeline_apply_operations", Arguments: json.RawMessage(`{"operations":[{"type":"trim","clipId":"c1","trimIn":1,"trimOut":4}]}`)}}},
			{Role: harness.RoleAssistant, Content: "已把 c1 修剪为 1–4 秒。"},
		},
		texts: []string{"", "", "已把 c1 修剪为 1–4 秒。"},
	}
	chatSvc := NewChatServiceWithAgent(projSvc, repository.NewMockAssetRepo(nil), timelineSvc, repository.NewMockEditRepo(), ai.NewMockLLM(), llm)

	var streamed strings.Builder
	res, err := chatSvc.ChatStreamWithOptions(context.Background(), 1, 1, "把 c1 修剪到 1 到 4 秒", "c1", false, func(s string) error {
		streamed.WriteString(s)
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, "已把 c1 修剪为 1–4 秒。", res.Reply)
	assert.Equal(t, res.Reply, streamed.String(), "streamed text must equal final reply")
	require.Len(t, res.Operations, 1)
	assert.Equal(t, "trim", res.Operations[0].Type)
	require.NotNil(t, res.Timeline, "non-dryRun harness edit must persist a new timeline version")
	assert.Greater(t, res.Timeline.Version, 1)

	// 模型第 2 轮的请求里应包含 timeline_get 的工具结果
	assert.Equal(t, []string{"timeline_get", "assets_list", "timeline_apply_operations"}, llm.toolsSeen[0])
}
