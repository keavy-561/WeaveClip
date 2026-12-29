package harness

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// scriptedLLM 按脚本依次返回 assistant 消息，用于测试循环逻辑。
type scriptedLLM struct {
	responses []*Message
	texts     []string // 与 responses 等长：每轮流式输出的文本
	calls     int
	reqs      []Request
}

func (s *scriptedLLM) Stream(_ context.Context, req Request, onText func(string)) (*Message, error) {
	i := s.calls
	s.calls++
	s.reqs = append(s.reqs, req)
	if i >= len(s.responses) {
		return nil, errors.New("no scripted response")
	}
	if onText != nil && i < len(s.texts) {
		for _, r := range s.texts[i] {
			onText(string(r))
		}
	}
	return s.responses[i], nil
}

func (s *scriptedLLM) CompleteText(context.Context, string, string) (string, error) {
	return "SUMMARY: user asked to cut clip c1.", nil
}
func (s *scriptedLLM) Name() string { return "scripted" }

func echoTool(reg *Registry, calls *[]string) {
	reg.Register(NewTool("echo", "echo args", map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}},
		func(_ context.Context, args json.RawMessage) (string, error) {
			*calls = append(*calls, string(args))
			return `{"ok":true,"args":` + string(args) + `}`, nil
		}))
}

func TestAgentLoop_RunsToolThenFinalAnswer(t *testing.T) {
	var calls []string
	reg := NewRegistry()
	echoTool(reg, &calls)
	llm := &scriptedLLM{
		responses: []*Message{
			{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "c1", Name: "echo", Arguments: json.RawMessage(`{"text":"hi"}`)}}},
			{Role: RoleAssistant, Content: "done"},
		},
		texts: []string{"", "done"},
	}
	var events []EventType
	agent := NewAgent(llm, AgentConfig{System: "sys", Tools: reg, OnEvent: func(e Event) { events = append(events, e.Type) }})
	res, err := agent.Run(context.Background(), nil, User("please echo"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Reply != "done" || res.ToolCalls != 1 || res.Turns != 2 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(calls) != 1 || !strings.Contains(calls[0], "hi") {
		t.Fatalf("tool not called: %v", calls)
	}
	// 第二轮请求应包含：user → assistant(tool_call) → tool 结果
	last := llm.reqs[1].Messages
	if len(last) != 3 || last[1].Role != RoleAssistant || last[2].Role != RoleTool || last[2].ToolCallID != "c1" {
		t.Fatalf("unexpected second request: %+v", last)
	}
	want := []EventType{EventAgentStart, EventTurnStart, EventMessageStart, EventMessageEnd, EventMessageStart, EventMessageEnd, EventToolExecutionStart, EventToolExecutionEnd, EventTurnEnd, EventTurnStart, EventMessageStart, EventTextDelta, EventTextDelta, EventTextDelta, EventTextDelta, EventMessageEnd, EventTurnEnd, EventAgentEnd}
	if strings.Join(toStr(events), ",") != strings.Join(toStr(want), ",") {
		t.Fatalf("event order:\n got %v\nwant %v", events, want)
	}
}

func toStr(e []EventType) []string {
	out := make([]string, len(e))
	for i := range e {
		out[i] = string(e[i])
	}
	return out
}

func TestAgentLoop_MaxTurnsAndUnknownTool(t *testing.T) {
	reg := NewRegistry()
	loop := &scriptedLLM{responses: []*Message{
		{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "x", Name: "missing"}}},
	}}
	agent := NewAgent(loop, AgentConfig{Tools: reg, MaxTurns: 1})
	res, err := agent.Run(context.Background(), nil, User("go"))
	if !errors.Is(err, ErrMaxTurns) {
		t.Fatalf("expected ErrMaxTurns, got %v", err)
	}
	// 未知工具应以错误结果回传，而不是中断
	last := res.Messages[len(res.Messages)-1]
	if last.Role != RoleTool || !last.IsError || !strings.Contains(last.Content, "unknown tool") {
		t.Fatalf("expected tool error message, got %+v", last)
	}
}

func TestAgentLoop_PanicInToolIsRecovered(t *testing.T) {
	reg := NewRegistry()
	reg.Register(NewTool("boom", "panic", nil, func(context.Context, json.RawMessage) (string, error) { panic("kaboom") }))
	llm := &scriptedLLM{responses: []*Message{
		{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "p", Name: "boom"}}},
		{Role: RoleAssistant, Content: "recovered"},
	}}
	res, err := NewAgent(llm, AgentConfig{Tools: reg}).Run(context.Background(), nil, User("x"))
	if err != nil || res.Reply != "recovered" {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	toolMsg := res.Messages[2]
	if !toolMsg.IsError || !strings.Contains(toolMsg.Content, "kaboom") {
		t.Fatalf("panic not surfaced as tool error: %+v", toolMsg)
	}
}

func TestNormalize_TruncatesDropsOrphansAndFillsMissing(t *testing.T) {
	pol := DefaultContextPolicy()
	pol.MaxToolOutputBytes = 100
	msgs := []Message{
		User("q"),
		{Role: RoleTool, ToolCallID: "orphan", Name: "x", Content: "lost"},
		{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "a", Name: "x"}, {ID: "b", Name: "y"}}},
		{Role: RoleTool, ToolCallID: "a", Name: "x", Content: strings.Repeat("z", 500)},
	}
	out := Normalize(msgs, pol)
	// user, assistant, truncated a, synthesized b
	if len(out) != 4 || out[1].Role != RoleAssistant || out[2].ToolCallID != "a" || out[3].ToolCallID != "b" || !out[3].IsError {
		t.Fatalf("unexpected normalize output: %+v", out)
	}
	if len(out[2].Content) >= 500 || !strings.Contains(out[2].Content, "truncated") {
		t.Fatalf("tool output not truncated: %d", len(out[2].Content))
	}
}

func TestCompact_ReplacesHistoryWithSummary(t *testing.T) {
	pol := DefaultContextPolicy()
	pol.KeepLastMessages = 2
	msgs := []Message{User("1"), Assistant("2"), User("3"), Assistant("4")}
	out, err := Compact(context.Background(), &scriptedLLM{}, msgs, pol)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 3 || out[0].Role != RoleUser || !strings.HasPrefix(out[0].Content, SummaryPrefix) || !strings.Contains(out[0].Content, "SUMMARY") {
		t.Fatalf("unexpected compact output: %+v", out)
	}
	if ShouldCompact(make([]Message, 0), pol) {
		t.Fatal("empty context should not need compaction")
	}
}

// ───────── 厂商流式解析（用 httptest 回放 SSE） ─────────

func TestOpenAIProvider_ParsesToolCallDeltas(t *testing.T) {
	sse := strings.Join([]string{
		`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"echo","arguments":""}}]}}]}`,
		`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"text\":"}}]}}]}`,
		`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"你好\"}"}}]}}]}`,
		`data: {"choices":[{"delta":{"content":"ok"},"finish_reason":"tool_calls"}]}`,
		`data: [DONE]`, "",
	}, "\n\n")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["stream"] != true || body["tools"] == nil {
			t.Errorf("missing stream/tools in request: %v", body)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(sse))
	}))
	defer srv.Close()
	p := NewOpenAIProvider("k", "m", srv.URL)
	var deltas []string
	msg, err := p.Stream(context.Background(), Request{System: "s", Messages: []Message{User("hi")}, Tools: []ToolDeclaration{{Name: "echo", Parameters: json.RawMessage(`{"type":"object"}`)}}}, func(d string) { deltas = append(deltas, d) })
	if err != nil {
		t.Fatal(err)
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].ID != "call_1" || msg.ToolCalls[0].Name != "echo" || msg.ToolCalls[0].Arguments[0] != '{' {
		t.Fatalf("bad tool call: %+v", msg.ToolCalls)
	}
	if !json.Valid(msg.ToolCalls[0].Arguments) || msg.Content != "ok" || strings.Join(deltas, "") != "ok" {
		t.Fatalf("bad content: %+v %v", msg, deltas)
	}
}

func TestAnthropicProvider_ParsesToolUseBlocks(t *testing.T) {
	sse := strings.Join([]string{
		`data: {"type":"content_block_start","index":0,"content_block":{"type":"text"}}`,
		`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Let me"}}`,
		`data: {"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"tu_1","name":"echo"}}`,
		`data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"text\":\"a\"}"}}`,
		`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"}}`, "",
	}, "\n\n")
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(sse))
	}))
	defer srv.Close()
	p := NewAnthropicProvider("k", "m", srv.URL)
	msg, err := p.Stream(context.Background(), Request{System: "s", Messages: []Message{
		User("q"), {Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "t0", Name: "x"}}}, ToolResult(ToolCall{ID: "t0", Name: "x"}, "r", false),
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Content != "Let me" || len(msg.ToolCalls) != 1 || msg.ToolCalls[0].ID != "tu_1" || string(msg.ToolCalls[0].Arguments) != `{"text":"a"}` {
		t.Fatalf("bad message: %+v", msg)
	}
	// tool_result 应被合并进 user 消息
	msgs := got["messages"].([]any)
	last := msgs[len(msgs)-1].(map[string]any)
	if last["role"] != "user" {
		t.Fatalf("tool_result must be in a user message: %v", last)
	}
}
