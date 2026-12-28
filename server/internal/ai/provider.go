package ai

import (
	"context"
	"os"
)

// StreamingLLMClient 可选的 token 级流式补全接口（Anthropic 与 OpenAI 客户端均已实现）。
type StreamingLLMClient interface {
	CompleteStream(ctx context.Context, system string, messages []Message, onDelta func(string) error) (string, error)
}

// LLMConfig LLM 提供方配置。
type LLMConfig struct {
	Provider         string // anthropic | openai（留空自动按可用 Key 选择）
	OpenAIKey        string
	OpenAIBaseURL    string
	OpenAIModel      string
	AnthropicKey     string
	AnthropicBaseURL string
	AnthropicModel   string
}

// BuildLLMClient 统一构建 LLM 客户端：配置 OPENAI_API_KEY 或 ANTHROPIC_API_KEY 即启用真实模型，
// 均未配置时回落 MockLLM（由上层启发式联调）。修复了此前只检查 ANTHROPIC_API_KEY 而忽略 OPENAI_API_KEY 的问题。
func BuildLLMClient(cfg LLMConfig) LLMClient {
	provider := cfg.Provider
	if provider == "" {
		provider = os.Getenv("AI_PROVIDER")
	}
	switch provider {
	case "openai":
		if cfg.OpenAIKey != "" {
			return NewOpenAIClient(cfg.OpenAIKey, cfg.OpenAIModel, cfg.OpenAIBaseURL)
		}
		if cfg.AnthropicKey != "" {
			return newAnthropicWithOpts(cfg)
		}
	case "anthropic":
		if cfg.AnthropicKey != "" {
			return newAnthropicWithOpts(cfg)
		}
		if cfg.OpenAIKey != "" {
			return NewOpenAIClient(cfg.OpenAIKey, cfg.OpenAIModel, cfg.OpenAIBaseURL)
		}
	default:
		if cfg.AnthropicKey != "" {
			return newAnthropicWithOpts(cfg)
		}
		if cfg.OpenAIKey != "" {
			return NewOpenAIClient(cfg.OpenAIKey, cfg.OpenAIModel, cfg.OpenAIBaseURL)
		}
	}
	return NewMockLLM()
}

func newAnthropicWithOpts(cfg LLMConfig) *AnthropicClient {
	c := NewAnthropicClient(cfg.AnthropicKey, cfg.AnthropicModel)
	if cfg.AnthropicBaseURL != "" {
		c.baseURL = cfg.AnthropicBaseURL
	}
	return c
}

// AsVisionClient 安全地提取多模态能力，不做硬类型断言（避免非 Vision LLM panic）。
func AsVisionClient(client LLMClient) VisionClient {
	if v, ok := client.(VisionClient); ok {
		return v
	}
	return nil
}
