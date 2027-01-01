package service

// BYOK 设置：用户在客户端填入自己的模型服务密钥，后端按用户解析出 harness.LLM。
// 桌面端数据库为本机 SQLite，密钥不会离开用户电脑；网页演示版不落库（由前端按请求传入，见 handler 层校验）。

import (
	"errors"
	"strings"
	"sync"

	"gorm.io/gorm"

	"github.com/weaveclip/server/internal/ai"
	"github.com/weaveclip/server/internal/harness"
	"github.com/weaveclip/server/internal/model"
)

var ErrAISettingInvalid = errors.New("invalid ai provider setting")

type AISettingsService struct {
	mu    sync.RWMutex
	cache map[uint]harness.LLM
	getDB func() *gorm.DB // nil 表示 mock 模式：仅内存
	mem   map[uint]model.AISetting
}

func NewAISettingsService(getDB func() *gorm.DB) *AISettingsService {
	return &AISettingsService{cache: map[uint]harness.LLM{}, getDB: getDB, mem: map[uint]model.AISetting{}}
}

func (s *AISettingsService) load(userID uint) (*model.AISetting, error) {
	db := s.getDB()
	if db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		if v, ok := s.mem[userID]; ok {
			return &v, nil
		}
		return nil, gorm.ErrRecordNotFound
	}
	var row model.AISetting
	if err := db.First(&row, "user_id = ?", userID).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// Get 返回脱敏后的配置（apiKey 只保留前 6 位）。
func (s *AISettingsService) Get(userID uint) (*model.AISetting, bool) {
	row, err := s.load(userID)
	if err != nil {
		return nil, false
	}
	out := *row
	out.APIKey = harness.RedactedKey(row.APIKey)
	return &out, true
}

// RawGet 返回未脱敏的 BYOK 配置，仅供服务端内部构造模型 / 转写客户端使用（绝不直接对外返回）。
func (s *AISettingsService) RawGet(userID uint) (*model.AISetting, bool) {
	row, err := s.load(userID)
	if err != nil || strings.TrimSpace(row.APIKey) == "" {
		return nil, false
	}
	return row, true
}

// LLMClientFor 按用户 BYOK 配置构造 ai.LLMClient（/generate 一句话生成与 /ai/outline 四幕大纲使用）；
// 未配置返回 nil，调用方回退服务端全局模型配置。
func (s *AISettingsService) LLMClientFor(userID uint) ai.LLMClient {
	row, ok := s.RawGet(userID)
	if !ok {
		return nil
	}
	if strings.EqualFold(row.Kind, "anthropic") {
		return ai.BuildLLMClient(ai.LLMConfig{
			Provider:         "anthropic",
			AnthropicKey:     row.APIKey,
			AnthropicBaseURL: row.BaseURL,
			AnthropicModel:   row.Model,
		})
	}
	return ai.BuildLLMClient(ai.LLMConfig{
		Provider:      "openai",
		OpenAIKey:     row.APIKey,
		OpenAIBaseURL: row.BaseURL,
		OpenAIModel:   row.Model,
	})
}

// WhisperConfigFor 返回该用户可用于语音转写的 OpenAI 兼容配置（Anthropic 无转写接口）。
// 未配置或非 OpenAI 兼容类型时返回空串，调用方回退服务端全局配置。
func (s *AISettingsService) WhisperConfigFor(userID uint) (apiKey, baseURL string) {
	row, ok := s.RawGet(userID)
	if !ok || strings.EqualFold(row.Kind, "anthropic") {
		return "", ""
	}
	return row.APIKey, row.BaseURL
}

// Save 校验并保存；空 APIKey 表示沿用已保存的密钥。
func (s *AISettingsService) Save(userID uint, in model.AISetting) error {
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	if in.Kind == "" {
		in.Kind = "openai"
	}
	if in.Kind != "openai" && in.Kind != "anthropic" {
		return ErrAISettingInvalid
	}
	in.BaseURL = strings.TrimSpace(in.BaseURL)
	in.Model = strings.TrimSpace(in.Model)
	if in.Model == "" {
		return ErrAISettingInvalid
	}
	if strings.TrimSpace(in.APIKey) == "" {
		if prev, err := s.load(userID); err == nil {
			in.APIKey = prev.APIKey
		}
	}
	if strings.TrimSpace(in.APIKey) == "" {
		return ErrAISettingInvalid
	}
	in.UserID = userID
	db := s.getDB()
	if db == nil {
		s.mu.Lock()
		s.mem[userID] = in
		s.mu.Unlock()
	} else if err := db.Save(&in).Error; err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.cache, userID)
	s.mu.Unlock()
	return nil
}

// LLMFor 返回该用户的模型客户端；未配置返回 nil。结果按用户缓存，Save 后失效。
func (s *AISettingsService) LLMFor(userID uint) harness.LLM {
	s.mu.RLock()
	cached, ok := s.cache[userID]
	s.mu.RUnlock()
	if ok {
		return cached
	}
	row, err := s.load(userID)
	if err != nil || strings.TrimSpace(row.APIKey) == "" {
		return nil
	}
	llm := harness.NewLLM(harness.ProviderConfig{Kind: row.Kind, BaseURL: row.BaseURL, APIKey: row.APIKey, Model: row.Model})
	s.mu.Lock()
	s.cache[userID] = llm
	s.mu.Unlock()
	return llm
}
