package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/weaveclip/server/internal/ai"
	"github.com/weaveclip/server/internal/harness"
	"github.com/weaveclip/server/internal/model"
)

func TestAISettings_SaveMaskResolveAndInvalidate(t *testing.T) {
	svc := NewAISettingsService(func() *gorm.DB { return nil })

	_, ok := svc.Get(7)
	assert.False(t, ok, "nothing configured yet")
	assert.Nil(t, svc.LLMFor(7))

	require.ErrorIs(t, svc.Save(7, model.AISetting{Kind: "weird", Model: "x", APIKey: "k"}), ErrAISettingInvalid)
	require.ErrorIs(t, svc.Save(7, model.AISetting{Kind: "openai", APIKey: "k"}), ErrAISettingInvalid, "model required")
	require.NoError(t, svc.Save(7, model.AISetting{Kind: "OpenAI", BaseURL: " https://api.example.com/v1 ", APIKey: "sk-1234567890", Model: " gpt-x "}))

	got, ok := svc.Get(7)
	require.True(t, ok)
	assert.Equal(t, "openai", got.Kind)
	assert.Equal(t, "https://api.example.com/v1", got.BaseURL)
	assert.Equal(t, "gpt-x", got.Model)
	assert.Equal(t, "sk-123…", got.APIKey, "api key must be masked")
	assert.NotContains(t, got.APIKey, "7890")

	llm := svc.LLMFor(7)
	require.NotNil(t, llm)
	assert.Equal(t, "openai:gpt-x", llm.Name())
	assert.Same(t, llm, svc.LLMFor(7), "cached per user")

	// 留空 apiKey 沿用旧密钥；切换到 anthropic 后缓存失效
	require.NoError(t, svc.Save(7, model.AISetting{Kind: "anthropic", Model: "claude-x"}))
	row, _ := svc.Get(7)
	assert.Equal(t, "sk-123…", row.APIKey, "blank apiKey keeps the stored key")
	assert.Equal(t, "anthropic:claude-x", svc.LLMFor(7).Name())

	assert.Nil(t, svc.LLMFor(8), "other users unaffected")
	_ = harness.RedactedKey
}

func TestAISettings_BYOKClientForGenerateOutlineAndWhisper(t *testing.T) {
	svc := NewAISettingsService(func() *gorm.DB { return nil })

	// 未配置：返回 nil / 空，调用方回退全局配置
	assert.Nil(t, svc.LLMClientFor(9))
	k, b := svc.WhisperConfigFor(9)
	assert.Empty(t, k)
	assert.Empty(t, b)

	// OpenAI 兼容配置：生成/大纲可用真实客户端，Whisper 转写沿用同一份 key + 中转地址
	require.NoError(t, svc.Save(9, model.AISetting{Kind: "openai", BaseURL: "https://relay.example.com/v1", APIKey: "sk-byok-123456", Model: "gpt-4o-mini"}))
	client := svc.LLMClientFor(9)
	require.NotNil(t, client)
	_, isMock := client.(*ai.MockLLM)
	assert.False(t, isMock, "BYOK must build a real client")
	_, isOpenAI := client.(*ai.OpenAIClient)
	assert.True(t, isOpenAI, "openai kind should build an OpenAI-compatible client")
	k, b = svc.WhisperConfigFor(9)
	assert.Equal(t, "sk-byok-123456", k)
	assert.Equal(t, "https://relay.example.com/v1", b)

	// Anthropic 无 OpenAI 兼容转写接口：只给建模用，不返回 Whisper 配置
	require.NoError(t, svc.Save(9, model.AISetting{Kind: "anthropic", APIKey: "sk-ant-xyz987", Model: "claude-x"}))
	k, b = svc.WhisperConfigFor(9)
	assert.Empty(t, k)
	assert.Empty(t, b)
	client = svc.LLMClientFor(9)
	require.NotNil(t, client)
	_, isAnthropic := client.(*ai.AnthropicClient)
	assert.True(t, isAnthropic, "anthropic kind should build an Anthropic client")
}
