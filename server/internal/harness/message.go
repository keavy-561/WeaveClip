package harness

import (
	"context"
	"encoding/json"
)

// Role 消息角色。
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// ToolCall 模型发起的一次工具调用。
type ToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"` // JSON 对象（可能为空）
}

// Message 与厂商无关的对话消息。system 提示词单独通过 Request.System 传递。
type Message struct {
	Role Role `json:"role"`
	// Content 文本内容；assistant 消息在只有工具调用时可为空。
	Content string `json:"content"`
	// ToolCalls 仅 assistant 消息使用。
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`
	// ToolCallID / Name 仅 tool 消息使用。
	ToolCallID string `json:"tool_call_id,omitempty"`
	Name       string `json:"name,omitempty"`
	// IsError 标记工具执行失败，部分厂商需要显式告知模型。
	IsError bool `json:"is_error,omitempty"`
}

func User(text string) Message      { return Message{Role: RoleUser, Content: text} }
func Assistant(text string) Message { return Message{Role: RoleAssistant, Content: text} }
func ToolResult(call ToolCall, content string, isErr bool) Message {
	return Message{Role: RoleTool, ToolCallID: call.ID, Name: call.Name, Content: content, IsError: isErr}
}

// Request 一次模型请求。
type Request struct {
	System   string
	Messages []Message
	Tools    []ToolDeclaration
	// MaxTokens 0 表示由实现决定默认值。
	MaxTokens int
}

// LLM 支持 tool calling 与流式文本的模型接口。
type LLM interface {
	// Stream 发起一次补全：文本增量通过 onText 回调，返回完整的 assistant 消息（含工具调用）。
	Stream(ctx context.Context, req Request, onText func(string)) (*Message, error)
	// CompleteText 无工具的纯文本补全（用于上下文压缩摘要）。
	CompleteText(ctx context.Context, system, user string) (string, error)
	// Name 用于日志与诊断。
	Name() string
}
