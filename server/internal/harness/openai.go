package harness

// OpenAI Chat Completions 兼容实现（含 tool calling 流式解析）。
// 请求/流式解析沿用本仓库 internal/ai/llm_openai.go 的写法；tool_calls 增量按 index 聚合是 OpenAI 规范要求。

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

type OpenAIProvider struct {
	apiKey  string
	model   string
	baseURL string
	maxTok  int
	http    *http.Client
}

func NewOpenAIProvider(apiKey, model, baseURL string) *OpenAIProvider {
	if model == "" {
		model = "gpt-4o-mini"
	}
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	return &OpenAIProvider{apiKey: apiKey, model: model, baseURL: strings.TrimRight(baseURL, "/"), maxTok: 16384,
		http: &http.Client{Timeout: 180 * time.Second}}
}

func (p *OpenAIProvider) Name() string { return "openai:" + p.model }

type oaMessage struct {
	Role       string       `json:"role"`
	Content    any          `json:"content"`
	ToolCalls  []oaToolCall `json:"tool_calls,omitempty"`
	ToolCallID string       `json:"tool_call_id,omitempty"`
	Name       string       `json:"name,omitempty"`
}

type oaToolCall struct {
	Index    *int   `json:"index,omitempty"`
	ID       string `json:"id,omitempty"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments,omitempty"`
	} `json:"function"`
}

type oaTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Parameters  json.RawMessage `json:"parameters"`
	} `json:"function"`
}

type oaRequest struct {
	Model     string      `json:"model"`
	Messages  []oaMessage `json:"messages"`
	Tools     []oaTool    `json:"tools,omitempty"`
	MaxTokens int         `json:"max_tokens,omitempty"`
	Stream    bool        `json:"stream,omitempty"`
}

type oaChunk struct {
	Choices []struct {
		Delta struct {
			Content   string       `json:"content"`
			ToolCalls []oaToolCall `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func toOA(messages []Message) []oaMessage {
	out := make([]oaMessage, 0, len(messages))
	for _, m := range messages {
		om := oaMessage{Role: string(m.Role), ToolCallID: m.ToolCallID, Name: m.Name}
		content := m.Content
		if m.IsError {
			content = "[tool error] " + content
		}
		// OpenAI 不接受 assistant 的 null content
		om.Content = content
		for _, tc := range m.ToolCalls {
			var c oaToolCall
			c.ID, c.Type = tc.ID, "function"
			c.Function.Name = tc.Name
			c.Function.Arguments = string(tc.Arguments)
			om.ToolCalls = append(om.ToolCalls, c)
		}
		out = append(out, om)
	}
	return out
}

func (p *OpenAIProvider) post(ctx context.Context, payload any) (*http.Response, error) {
	if p.apiKey == "" {
		return nil, errors.New("openai api key not configured")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	resp, err := p.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		resp.Body.Close()
		return nil, fmt.Errorf("openai api status %d: %.300s", resp.StatusCode, string(data))
	}
	return resp, nil
}

func (p *OpenAIProvider) Stream(ctx context.Context, req Request, onText func(string)) (*Message, error) {
	payload := oaRequest{Model: p.model, Messages: toOA(req.Messages), Stream: true, MaxTokens: reqOr(req.MaxTokens, p.maxTok)}
	for _, t := range req.Tools {
		var ot oaTool
		ot.Type = "function"
		ot.Function.Name, ot.Function.Description, ot.Function.Parameters = t.Name, t.Description, t.Parameters
		payload.Tools = append(payload.Tools, ot)
	}
	if req.System != "" {
		payload.Messages = append([]oaMessage{{Role: "system", Content: req.System}}, payload.Messages...)
	}
	resp, err := p.post(ctx, payload)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var content strings.Builder
	calls := map[int]*ToolCall{}
	order := []int{}
	err = scanSSE(resp.Body, func(data string) error {
		if strings.TrimSpace(data) == "[DONE]" {
			return nil
		}
		var chunk oaChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return nil
		}
		if chunk.Error != nil {
			return fmt.Errorf("openai stream error: %s", chunk.Error.Message)
		}
		for _, c := range chunk.Choices {
			if c.FinishReason == "length" {
				return fmt.Errorf("openai response truncated by max_tokens (%d)", payload.MaxTokens)
			}
			if c.Delta.Content != "" {
				content.WriteString(c.Delta.Content)
				if onText != nil {
					onText(c.Delta.Content)
				}
			}
			for _, tc := range c.Delta.ToolCalls {
				idx := 0
				if tc.Index != nil {
					idx = *tc.Index
				}
				cur, ok := calls[idx]
				if !ok {
					cur = &ToolCall{}
					calls[idx] = cur
					order = append(order, idx)
				}
				if tc.ID != "" {
					cur.ID = tc.ID
				}
				if tc.Function.Name != "" {
					cur.Name = tc.Function.Name
				}
				cur.Arguments = append(cur.Arguments, tc.Function.Arguments...)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	msg := &Message{Role: RoleAssistant, Content: content.String()}
	for _, idx := range order {
		args := calls[idx].Arguments
		if len(bytes.TrimSpace(args)) == 0 {
			args = json.RawMessage(`{}`)
		}
		calls[idx].Arguments = args
		msg.ToolCalls = append(msg.ToolCalls, *calls[idx])
	}
	return msg, nil
}

func (p *OpenAIProvider) CompleteText(ctx context.Context, system, user string) (string, error) {
	msgs := toOA([]Message{User(user)})
	if system != "" {
		msgs = append([]oaMessage{{Role: "system", Content: system}}, msgs...)
	}
	resp, err := p.post(ctx, oaRequest{Model: p.model, Messages: msgs, MaxTokens: p.maxTok})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", errors.New("openai returned no choices")
	}
	return out.Choices[0].Message.Content, nil
}

func reqOr(v, def int) int {
	if v > 0 {
		return v
	}
	return def
}

// scanSSE 逐条产出 SSE 的 data: 行。
func scanSSE(r io.Reader, cb func(data string) error) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	var data []string
	flush := func() error {
		if len(data) == 0 {
			return nil
		}
		joined := strings.Join(data, "\n")
		data = nil
		return cb(joined)
	}
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "":
			if err := flush(); err != nil {
				return err
			}
		case strings.HasPrefix(line, "data:"):
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	return flush()
}
