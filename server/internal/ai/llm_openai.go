package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// OpenAIClient 直连 OpenAI /chat/completions（兼容 DeepSeek、Moonshot、Qwen、OpenRouter 等 OpenAI 兼容端点）。
type OpenAIClient struct {
	apiKey     string
	model      string
	baseURL    string
	maxTokens  int
	httpClient *http.Client
}

// NewOpenAIClient 创建 OpenAI 兼容客户端。baseURL 为空默认 https://api.openai.com/v1。
func NewOpenAIClient(apiKey, model, baseURL string) *OpenAIClient {
	if model == "" {
		model = "gpt-4o-mini"
	}
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	return &OpenAIClient{
		apiKey:    apiKey,
		model:     model,
		baseURL:   strings.TrimRight(baseURL, "/"),
		maxTokens: 16384,
		httpClient: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

type openAIMessageContent struct {
	Role    string `json:"role"`
	Content any    `json:"content"` // string 或 []map[string]any（多模态）
}

type openAIRequest struct {
	Model     string                 `json:"model"`
	MaxTokens int                    `json:"max_tokens,omitempty"`
	Messages  []openAIMessageContent `json:"messages"`
	Stream    bool                   `json:"stream,omitempty"`
}

type openAIChoice struct {
	Message struct {
		Content string `json:"content"`
	} `json:"message"`
	Delta struct {
		Content string `json:"content"`
	} `json:"delta"`
	FinishReason string `json:"finish_reason"`
}

type openAIResponse struct {
	Choices []openAIChoice `json:"choices"`
	Error   *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (c *OpenAIClient) endpointURL() string { return c.baseURL + "/chat/completions" }

func (c *OpenAIClient) do(ctx context.Context, payload openAIRequest) (*http.Response, error) {
	if c.apiKey == "" {
		return nil, ErrLLMNotConfigured
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpointURL(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	if payload.Stream {
		req.Header.Set("Accept", "text/event-stream")
	}
	// 流式请求不设客户端整体超时（由 ctx 控制取消），非流式使用 120s 超时 client
	client := c.httpClient
	if payload.Stream {
		client = &http.Client{Timeout: 0}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("openai request: %w", err)
	}
	return resp, nil
}

func (c *OpenAIClient) textMessages(system string, messages []Message) []openAIMessageContent {
	out := make([]openAIMessageContent, 0, len(messages)+1)
	if system != "" {
		out = append(out, openAIMessageContent{Role: "system", Content: system})
	}
	for _, m := range messages {
		out = append(out, openAIMessageContent{Role: m.Role, Content: m.Content})
	}
	return out
}

// Complete 实现 LLMClient。
func (c *OpenAIClient) Complete(ctx context.Context, system string, messages []Message) (string, error) {
	return c.completeMessages(ctx, c.textMessages(system, messages))
}

func (c *OpenAIClient) completeMessages(ctx context.Context, msgs []openAIMessageContent) (string, error) {
	resp, err := c.do(ctx, openAIRequest{Model: c.model, MaxTokens: c.maxTokens, Messages: msgs})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", fmt.Errorf("read openai response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("openai api status %d: %.200s", resp.StatusCode, string(data))
	}
	var parsed openAIResponse
	if err := json.Unmarshal(data, &parsed); err != nil {
		return "", fmt.Errorf("parse openai response: %w", err)
	}
	if parsed.Error != nil {
		return "", fmt.Errorf("openai api error: %s", parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("openai response has no choices")
	}
	choice := parsed.Choices[0]
	if choice.FinishReason == "length" {
		return "", fmt.Errorf("openai response truncated by max_tokens (%d)", c.maxTokens)
	}
	if choice.Message.Content == "" {
		return "", errors.New("openai response has no text content")
	}
	return choice.Message.Content, nil
}

// CompleteStream 实现 StreamingLLMClient：逐 SSE chunk 回调 delta 文本。
func (c *OpenAIClient) CompleteStream(ctx context.Context, system string, messages []Message, onDelta func(string) error) (string, error) {
	resp, err := c.do(ctx, openAIRequest{Model: c.model, MaxTokens: c.maxTokens, Messages: c.textMessages(system, messages), Stream: true})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		return "", fmt.Errorf("openai api status %d: %.200s", resp.StatusCode, string(data))
	}

	var full strings.Builder
	err = scanSSEData(resp.Body, func(data string) error {
		if strings.TrimSpace(data) == "[DONE]" {
			return nil
		}
		var chunk openAIResponse
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			// 跳过非 JSON 的注释/心跳行
			return nil
		}
		if chunk.Error != nil {
			return fmt.Errorf("openai stream error: %s", chunk.Error.Message)
		}
		for _, choice := range chunk.Choices {
			if choice.FinishReason == "length" {
				return fmt.Errorf("openai response truncated by max_tokens (%d)", c.maxTokens)
			}
			if choice.Delta.Content != "" {
				full.WriteString(choice.Delta.Content)
				if onDelta != nil {
					if err := onDelta(choice.Delta.Content); err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if full.Len() == 0 {
		return "", errors.New("openai stream returned no text")
	}
	return full.String(), nil
}

// CompleteVision 实现 VisionClient（OpenAI image_url data URL 格式）。
func (c *OpenAIClient) CompleteVision(ctx context.Context, system, userText string, images []VisionImage) (string, error) {
	content := make([]map[string]any, 0, len(images)+1)
	if len(images) > 0 {
		// OpenAI 兼容多模态顺序：图片与文本混排均可，图片在前
		for _, img := range images {
			ct := img.MediaType
			if ct == "" {
				ct = "image/jpeg"
			}
			content = append(content, map[string]any{
				"type":      "image_url",
				"image_url": map[string]string{"url": "data:" + ct + ";base64," + img.Base64},
			})
		}
	}
	content = append(content, map[string]any{"type": "text", "text": userText})
	msgs := make([]openAIMessageContent, 0, 2)
	if system != "" {
		msgs = append(msgs, openAIMessageContent{Role: "system", Content: system})
	}
	msgs = append(msgs, openAIMessageContent{Role: "user", Content: content})
	return c.completeMessages(ctx, msgs)
}

// scanSSEData 解析 Server-Sent Events 流，对每个 data: 负载回调 cb（支持多行 data 拼接与 CRLF）。
func scanSSEData(body io.Reader, cb func(data string) error) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64*1024), 4<<20)
	var dataLines []string
	flush := func() error {
		if len(dataLines) == 0 {
			return nil
		}
		payload := strings.Join(dataLines, "\n")
		dataLines = nil
		return cb(payload)
	}
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if line == "" {
			if err := flush(); err != nil {
				return err
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue // SSE comment heartbeat
		}
		if strings.HasPrefix(line, "data:") {
			v := strings.TrimPrefix(line, "data:")
			v = strings.TrimPrefix(v, " ")
			dataLines = append(dataLines, v)
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return flush()
}
