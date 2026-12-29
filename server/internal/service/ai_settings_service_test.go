package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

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
