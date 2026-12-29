package harness

// BYOK（Bring Your Own Key）：AI 能力调用用户自己在设置里填入的模型服务，
// 密钥只保存在本机（桌面端）或由调用方按请求传入（网页演示版不落库）。

import (
	"os"
	"strings"
)

// ProviderConfig 用户自定义模型服务配置。
type ProviderConfig struct {
	// Kind: openai（含 OpenAI 兼容端点）| anthropic
	Kind    string `json:"kind"`
	BaseURL string `json:"base_url,omitempty"`
	APIKey  string `json:"api_key"`
	Model   string `json:"model"`
}

// NewLLM 按配置创建 LLM。
func NewLLM(cfg ProviderConfig) LLM {
	switch strings.ToLower(strings.TrimSpace(cfg.Kind)) {
	case "anthropic":
		return NewAnthropicProvider(cfg.APIKey, cfg.Model, cfg.BaseURL)
	default:
		return NewOpenAIProvider(cfg.APIKey, cfg.Model, cfg.BaseURL)
	}
}

// FromEnv 从环境变量读取（服务器/本地开发）；未配置返回 nil。
//
//	AI_PROVIDER=openai|anthropic, OPENAI_API_KEY/OPENAI_BASE_URL/OPENAI_MODEL,
//	ANTHROPIC_API_KEY/ANTHROPIC_BASE_URL/ANTHROPIC_MODEL
func FromEnv() LLM {
	provider := strings.ToLower(strings.TrimSpace(os.Getenv("AI_PROVIDER")))
	oa := ProviderConfig{Kind: "openai", APIKey: os.Getenv("OPENAI_API_KEY"), BaseURL: os.Getenv("OPENAI_BASE_URL"), Model: os.Getenv("OPENAI_MODEL")}
	an := ProviderConfig{Kind: "anthropic", APIKey: os.Getenv("ANTHROPIC_API_KEY"), BaseURL: os.Getenv("ANTHROPIC_BASE_URL"), Model: os.Getenv("ANTHROPIC_MODEL")}
	switch provider {
	case "openai":
		if oa.APIKey != "" {
			return NewLLM(oa)
		}
		if an.APIKey != "" {
			return NewLLM(an)
		}
	case "anthropic":
		if an.APIKey != "" {
			return NewLLM(an)
		}
		if oa.APIKey != "" {
			return NewLLM(oa)
		}
	default:
		if an.APIKey != "" {
			return NewLLM(an)
		}
		if oa.APIKey != "" {
			return NewLLM(oa)
		}
	}
	return nil
}

// RedactedKey 供日志使用：只保留前 6 位。
func RedactedKey(key string) string {
	if len(key) <= 6 {
		return "***"
	}
	return key[:6] + "…"
}
