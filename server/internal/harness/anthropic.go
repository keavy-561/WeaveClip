package harness

// Anthropic Messages API 实现（含 tool_use 流式解析）。
// 基础请求结构沿用本仓库 internal/ai/llm.go 的 AnthropicClient；tool_use 事件按 Anthropic 流式规范解析：
// content_block_start(tool_use) → content_block_delta(input_json_delta) → content_block_stop。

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

type AnthropicProvider struct {
	apiKey  string
	model   string
	baseURL string
	maxTok  int
	http    *http.Client
}

func NewAnthropicProvider(apiKey, model, baseURL string) *AnthropicProvider {
	if model == "" {
		model = "claude-sonnet-4-20250514"
	}
	if baseURL == "" {
		baseURL = "https://api.anthropic.com"
	}
	return &AnthropicProvider{apiKey: apiKey, model: model, baseURL: strings.TrimRight(baseURL, "/"), maxTok: 16384,
		http: &http.Client{Timeout: 180 * time.Second}}
}

func (p *AnthropicProvider) Name() string { return "anthropic:" + p.model }

type anBlock struct {
	Type      string `json:"type"`
	Text      string `json:"text,omitempty"`
	ID        string `json:"id,omitempty"`
	Name      string `json:"name,omitempty"`
	Input     any    `json:"input,omitempty"`
	ToolUseID string `json:"tool_use_id,omitempty"`
	Content   any    `json:"content,omitempty"`
}
type anMessage struct {
	Role    string    `json:"role"`
	Content []anBlock `json:"content"`
}
type anTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"input_schema"`
}
type anRequest struct {
	Model     string      `json:"model"`
	MaxTokens int         `json:"max_tokens"`
	System    string      `json:"system,omitempty"`
	Messages  []anMessage `json:"messages"`
	Tools     []anTool    `json:"tools,omitempty"`
	Stream    bool        `json:"stream,omitempty"`
}

func toAN(messages []Message) []anMessage {
	out := make([]anMessage, 0, len(messages))
	for _, m := range messages {
		switch m.Role {
		case RoleUser:
			out = append(out, anMessage{Role: "user", Content: []anBlock{{Type: "text", Text: m.Content}}})
		case RoleAssistant:
			blocks := []anBlock{}
			if strings.TrimSpace(m.Content) != "" {
				blocks = append(blocks, anBlock{Type: "text", Text: m.Content})
			}
			for _, tc := range m.ToolCalls {
				var input any
				if len(bytes.TrimSpace(tc.Arguments)) > 0 {
					_ = json.Unmarshal(tc.Arguments, &input)
				}
				blocks = append(blocks, anBlock{Type: "tool_use", ID: tc.ID, Name: tc.Name, Input: input})
			}
			out = append(out, anMessage{Role: "assistant", Content: blocks})
		case RoleTool:
			// Anthropic 要求 tool_result 位于 user 消息内；与上一条 user 合并
			content := m.Content
			if m.IsError {
				content = "[tool error] " + content
			}
			block := anBlock{Type: "tool_result", ToolUseID: m.ToolCallID, Content: content}
			if n := len(out); n > 0 && out[n-1].Role == "user" {
				out[n-1].Content = append(out[n-1].Content, block)
			} else {
				out = append(out, anMessage{Role: "user", Content: []anBlock{block}})
			}
		}
	}
	return out
}

func (p *AnthropicProvider) post(ctx context.Context, payload any) (*http.Response, error) {
	if p.apiKey == "" {
		return nil, errors.New("anthropic api key not configured")
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", p.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	resp, err := p.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		resp.Body.Close()
		return nil, fmt.Errorf("anthropic api status %d: %.300s", resp.StatusCode, string(data))
	}
	return resp, nil
}

type anStreamEvent struct {
	Type         string   `json:"type"`
	Index        int      `json:"index"`
	ContentBlock *anBlock `json:"content_block,omitempty"`
	Delta        struct {
		Type        string `json:"type"`
		Text        string `json:"text"`
		PartialJSON string `json:"partial_json"`
		StopReason  string `json:"stop_reason"`
	} `json:"delta"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (p *AnthropicProvider) Stream(ctx context.Context, req Request, onText func(string)) (*Message, error) {
	payload := anRequest{Model: p.model, MaxTokens: reqOr(req.MaxTokens, p.maxTok), System: req.System, Messages: toAN(req.Messages), Stream: true}
	for _, t := range req.Tools {
		payload.Tools = append(payload.Tools, anTool{Name: t.Name, Description: t.Description, InputSchema: t.Parameters})
	}
	resp, err := p.post(ctx, payload)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var text strings.Builder
	blocks := map[int]*struct {
		typ, id, name string
		args          strings.Builder
	}{}
	maxIdx := -1
	err = scanSSE(resp.Body, func(data string) error {
		var ev anStreamEvent
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			return nil
		}
		if ev.Error != nil {
			return fmt.Errorf("anthropic stream error: %s", ev.Error.Message)
		}
		if ev.Index > maxIdx {
			maxIdx = ev.Index
		}
		switch ev.Type {
		case "content_block_start":
			if ev.ContentBlock != nil {
				b := &struct {
					typ, id, name string
					args          strings.Builder
				}{typ: ev.ContentBlock.Type, id: ev.ContentBlock.ID, name: ev.ContentBlock.Name}
				blocks[ev.Index] = b
			}
		case "content_block_delta":
			b := blocks[ev.Index]
			if b == nil {
				return nil
			}
			switch ev.Delta.Type {
			case "text_delta":
				text.WriteString(ev.Delta.Text)
				if onText != nil {
					onText(ev.Delta.Text)
				}
			case "input_json_delta":
				b.args.WriteString(ev.Delta.PartialJSON)
			}
		case "message_delta":
			if ev.Delta.StopReason == "max_tokens" {
				return fmt.Errorf("anthropic response truncated by max_tokens (%d)", payload.MaxTokens)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	msg := &Message{Role: RoleAssistant, Content: text.String()}
	for i := 0; i <= maxIdx; i++ {
		b := blocks[i]
		if b == nil || b.typ != "tool_use" {
			continue
		}
		args := json.RawMessage(strings.TrimSpace(b.args.String()))
		if len(args) == 0 {
			args = json.RawMessage(`{}`)
		}
		if !json.Valid(args) {
			args = json.RawMessage(`{}`)
		}
		msg.ToolCalls = append(msg.ToolCalls, ToolCall{ID: b.id, Name: b.name, Arguments: args})
	}
	return msg, nil
}

func (p *AnthropicProvider) CompleteText(ctx context.Context, system, user string) (string, error) {
	resp, err := p.post(ctx, anRequest{Model: p.model, MaxTokens: p.maxTok, System: system, Messages: toAN([]Message{User(user)})})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		Content []anBlock `json:"content"`
	}
	if err := json.NewDecoder(bufio.NewReader(resp.Body)).Decode(&out); err != nil {
		return "", err
	}
	var sb strings.Builder
	for _, b := range out.Content {
		if b.Type == "text" {
			sb.WriteString(b.Text)
		}
	}
	return sb.String(), nil
}
