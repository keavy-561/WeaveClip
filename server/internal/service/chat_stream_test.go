package service

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weaveclip/server/internal/ai"
	"github.com/weaveclip/server/internal/repository"
)

type fakeStreamLLM struct {
	tokens []string
}

func (f *fakeStreamLLM) Complete(ctx context.Context, system string, messages []ai.Message) (string, error) {
	return strings.Join(f.tokens, ""), nil
}

func (f *fakeStreamLLM) CompleteStream(ctx context.Context, system string, messages []ai.Message, onDelta func(string) error) (string, error) {
	var full strings.Builder
	for _, t := range f.tokens {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		full.WriteString(t)
		if err := onDelta(t); err != nil {
			return "", err
		}
	}
	return full.String(), nil
}

func TestChatStreamWithOptionsStreamsOnlyNaturalLanguageAndDryRunDoesNotPersist(t *testing.T) {
	projSvc := NewProjectService(repository.NewMockProjectRepo())
	timelineSvc := NewTimelineService(repository.NewMockTimelineRepo(), projSvc)
	seed := []byte(`{"version":"1.0","fps":30,"duration":10,"tracks":[{"id":"v1-main","type":"video","clips":[{"id":"c1","assetId":"1","type":"video","start":0,"end":6}]}]}`)
	_, err := timelineSvc.SaveInternal(1, seed, "seed")
	require.NoError(t, err)

	llm := &fakeStreamLLM{tokens: []string{
		`{"mess`, `age":"已为你`, `调好亮度，",`, `"operations":[{"type":"`, `adjust_color","clipId":"c1",`, `"brightness":12}]}`, `"extra":1}`, // 故意在 message 完整后多拼内容不影响
	}}
	// 使用干净合法 JSON（上面的拼接合并后需保证有效）
	llm.tokens = []string{
		`{"mess`, `age":"已为你`, `调好亮度，`, `并加了转场。",`, `"operations":[{"type":"adjust_color","clipId":"c1","brightness":12},{"type":"set_transition","clipId":"c1","transition":"fade"}]}`,
	}
	chatSvc := NewChatService(projSvc, repository.NewMockAssetRepo(nil), timelineSvc, repository.NewMockEditRepo(), llm)

	var streamed strings.Builder
	var deltaCalls int
	res, err := chatSvc.ChatStreamWithOptions(context.Background(), 1, 1, "调亮一点并加转场", "c1", true, func(s string) error {
		streamed.WriteString(s)
		deltaCalls++
		return nil
	})
	require.NoError(t, err)
	assert.Greater(t, deltaCalls, 1, "reply should arrive as multiple incremental deltas")
	assert.Equal(t, "已为你调好亮度，并加了转场。", streamed.String(), "streamed text must be pure message without JSON braces or ops")
	assert.Equal(t, res.Reply, streamed.String())
	assert.Len(t, res.Operations, 2)

	// dryRun 不落库
	latest, err := timelineSvc.GetLatest(1, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, latest.Version)

	// 非 dryRun 正式提交并生成新版本
	res2, err := chatSvc.ChatStreamWithOptions(context.Background(), 1, 1, "正式调亮", "c1", false, func(s string) error { return nil })
	require.NoError(t, err)
	require.NotNil(t, res2.Timeline)
	latest2, err := timelineSvc.GetLatest(1, 1)
	require.NoError(t, err)
	assert.Equal(t, 2, latest2.Version)
	assert.Contains(t, string(latest2.TimelineJSON), "brightness")
}
