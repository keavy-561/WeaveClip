package harness

// Agent 循环：按 earendil-works/pi `packages/agent/src/agent-loop.ts`（MIT）移植为 Go。
//
// pi 的循环结构（保留）：
//   agentLoop(prompts, context, config) → emit agent_start / turn_start / message_start|end，
//   然后 runLoop：每轮调用模型 → 若有工具调用则逐个 emit tool_execution_start|end 并把结果追加进上下文 →
//   直到模型不再调用工具或达到 maxTurns；最后 emit turn_end / agent_end。
// 与 pi 的差异：事件通过 Go channel + 回调两种方式暴露；工具执行串行（剪辑工具需要对同一时间线顺序应用）。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// EventType 事件类型（命名对齐 pi 的 AgentEvent type）。
type EventType string

const (
	EventAgentStart         EventType = "agent_start"
	EventTurnStart          EventType = "turn_start"
	EventTurnEnd            EventType = "turn_end"
	EventMessageStart       EventType = "message_start"
	EventMessageEnd         EventType = "message_end"
	EventTextDelta          EventType = "text_delta"
	EventToolExecutionStart EventType = "tool_execution_start"
	EventToolExecutionEnd   EventType = "tool_execution_end"
	EventCompaction         EventType = "compaction"
	EventAgentEnd           EventType = "agent_end"
	EventError              EventType = "error"
)

// Event Agent 循环事件；Type 决定哪些字段有值。
type Event struct {
	Type      EventType `json:"type"`
	Turn      int       `json:"turn,omitempty"`
	Message   *Message  `json:"message,omitempty"`
	Delta     string    `json:"delta,omitempty"`
	ToolCall  *ToolCall `json:"tool_call,omitempty"`
	Result    string    `json:"result,omitempty"`
	IsError   bool      `json:"is_error,omitempty"`
	Error     string    `json:"error,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// AgentConfig 循环配置。
type AgentConfig struct {
	System      string
	Tools       *Registry
	MaxTurns    int           // 每轮 = 一次模型调用；0 表示 8
	Policy      ContextPolicy // 0 值字段会用 DefaultContextPolicy 补齐
	OnEvent     func(Event)
	ToolTimeout time.Duration // 0 表示 2 分钟
}

// AgentResult 一次运行的结果。
type AgentResult struct {
	Messages  []Message // 本次新增的消息（含 user 提示、assistant、tool）
	Reply     string    // 最后一条 assistant 的文本
	ToolCalls int
	Turns     int
	Compacted bool
}

// ErrMaxTurns 达到最大轮数仍未结束。
var ErrMaxTurns = errors.New("harness: max turns reached")

type Agent struct {
	llm LLM
	cfg AgentConfig
}

func NewAgent(llm LLM, cfg AgentConfig) *Agent {
	if cfg.MaxTurns <= 0 {
		cfg.MaxTurns = 8
	}
	if cfg.Tools == nil {
		cfg.Tools = NewRegistry()
	}
	if cfg.ToolTimeout <= 0 {
		cfg.ToolTimeout = 2 * time.Minute
	}
	if cfg.Policy.MaxToolOutputBytes <= 0 || cfg.Policy.CompactThresholdTokens <= 0 || cfg.Policy.KeepLastMessages <= 0 {
		cfg.Policy = DefaultContextPolicy()
	}
	return &Agent{llm: llm, cfg: cfg}
}

// SetOnEvent 替换事件回调（流式文本等）。
func (a *Agent) SetOnEvent(fn func(Event)) { a.cfg.OnEvent = fn }

func (a *Agent) emit(e Event) {
	if a.cfg.OnEvent != nil {
		e.Timestamp = time.Now()
		a.cfg.OnEvent(e)
	}
}

// Run 从历史消息 history 继续，追加 prompts 并运行到结束。
func (a *Agent) Run(ctx context.Context, history []Message, prompts ...Message) (*AgentResult, error) {
	if len(prompts) == 0 {
		return nil, errors.New("harness: no prompt messages")
	}
	a.emit(Event{Type: EventAgentStart})
	defer a.emit(Event{Type: EventAgentEnd})

	context := Normalize(append(append([]Message(nil), history...), prompts...), a.cfg.Policy)
	added := append([]Message(nil), prompts...)
	result := &AgentResult{Messages: added}

	a.emit(Event{Type: EventTurnStart, Turn: 1})
	for _, m := range prompts {
		a.emit(Event{Type: EventMessageStart, Message: &m})
		a.emit(Event{Type: EventMessageEnd, Message: &m})
	}

	turn := 1
	for {
		if turn > a.cfg.MaxTurns {
			return result, ErrMaxTurns
		}
		if ShouldCompact(context, a.cfg.Policy) {
			compacted, err := Compact(ctx, a.llm, context, a.cfg.Policy)
			if err == nil && len(compacted) < len(context) {
				context = compacted
				result.Compacted = true
				a.emit(Event{Type: EventCompaction, Result: compacted[0].Content})
			}
		}
		context = Normalize(context, a.cfg.Policy)

		msg := &Message{Role: RoleAssistant}
		a.emit(Event{Type: EventMessageStart, Message: msg})
		final, err := a.llm.Stream(ctx, Request{System: a.cfg.System, Messages: context, Tools: a.cfg.Tools.Declarations()}, func(delta string) {
			a.emit(Event{Type: EventTextDelta, Delta: delta, Turn: turn})
		})
		if err != nil {
			a.emit(Event{Type: EventError, Error: err.Error(), Turn: turn})
			return result, fmt.Errorf("harness: model stream: %w", err)
		}
		if final == nil {
			final = msg
		}
		if final.Role == "" {
			final.Role = RoleAssistant
		}
		a.emit(Event{Type: EventMessageEnd, Message: final, Turn: turn})
		context = append(context, *final)
		added = append(added, *final)
		result.Messages = added
		result.Reply = strings.TrimSpace(final.Content)
		result.Turns = turn

		if len(final.ToolCalls) == 0 {
			a.emit(Event{Type: EventTurnEnd, Turn: turn})
			return result, nil
		}

		for i := range final.ToolCalls {
			call := final.ToolCalls[i]
			if call.ID == "" {
				call.ID = fmt.Sprintf("call_%d_%d", turn, i)
				final.ToolCalls[i].ID = call.ID
			}
			result.ToolCalls++
			a.emit(Event{Type: EventToolExecutionStart, ToolCall: &call, Turn: turn})
			toolMsg := a.executeTool(ctx, call)
			a.emit(Event{Type: EventToolExecutionEnd, ToolCall: &call, Result: toolMsg.Content, IsError: toolMsg.IsError, Turn: turn})
			context = append(context, toolMsg)
			added = append(added, toolMsg)
		}
		result.Messages = added
		turn++
		a.emit(Event{Type: EventTurnEnd, Turn: turn - 1})
		a.emit(Event{Type: EventTurnStart, Turn: turn})
	}
}

func (a *Agent) executeTool(ctx context.Context, call ToolCall) Message {
	tool, ok := a.cfg.Tools.Get(call.Name)
	if !ok {
		return ToolResult(call, fmt.Sprintf(`{"error":"unknown tool %q"}`, call.Name), true)
	}
	if len(strings.TrimSpace(string(call.Arguments))) == 0 {
		call.Arguments = json.RawMessage(`{}`)
	}
	tctx, cancel := context.WithTimeout(ctx, a.cfg.ToolTimeout)
	defer cancel()
	out, err := SafeExecute(tctx, tool, call.Arguments)
	if err != nil {
		errObj, _ := json.Marshal(map[string]string{"error": err.Error()})
		return ToolResult(call, string(errObj), true)
	}
	return ToolResult(call, out, false)
}
