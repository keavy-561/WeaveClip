package service

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/weaveclip/server/internal/ai"
)

func TestGenerateService_BYOKResolverFallback(t *testing.T) {
	global := ai.NewPipeline(ai.NewMockLLM())
	s := &GenerateService{pipeline: global, whisperAPIKey: "sk-global", whisperBaseURL: "https://global/v1"}

	// 未注入解析器：使用全局管线与全局转写配置
	assert.Same(t, global, s.pipelineFor(1))
	k, b := s.whisperFor(1)
	assert.Equal(t, "sk-global", k)
	assert.Equal(t, "https://global/v1", b)

	byokPipeline := ai.NewPipeline(ai.NewMockLLM())
	s.SetPipelineResolver(func(userID uint) *ai.Pipeline {
		if userID == 7 {
			return byokPipeline
		}
		return nil
	})
	s.SetWhisperResolver(func(userID uint) (string, string) {
		if userID == 7 {
			return "sk-user", "https://user/v1"
		}
		return "", ""
	})

	// 配了 BYOK 的用户：生成用用户自己的管线，转写用用户自己的 key
	assert.Same(t, byokPipeline, s.pipelineFor(7))
	// 未配置 / 返回 nil 的用户：回退全局
	assert.Same(t, global, s.pipelineFor(8))
	k, b = s.whisperFor(7)
	assert.Equal(t, "sk-user", k)
	assert.Equal(t, "https://user/v1", b)
	k, b = s.whisperFor(8)
	assert.Equal(t, "sk-global", k)
	assert.Equal(t, "https://global/v1", b)
}
