// Package harness 是 WeaveClip 的 AI Agent Harness：工具注册、模型调用循环、上下文工程与流式事件。
//
// 来源与许可（详见仓库根目录 THIRD_PARTY_NOTICES.md）：
//   - 工具接口 / 注册表 / panic 恢复：参考并改写自 google/adk-go `internal/toolinternal/tool.go`（Apache-2.0）。
//   - Agent 循环与事件模型：按 earendil-works/pi `packages/agent/src/agent-loop.ts`（MIT）的结构移植为 Go。
//   - 上下文归一化与压缩提示词：按 openai/codex `context_manager/normalize.rs`、`compact.rs`（Apache-2.0）的思路移植。
package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime/debug"
	"strings"
)

// Tool 是 Agent 可调用的工具。Parameters 返回 JSON Schema（type=object）。
type Tool interface {
	Name() string
	Description() string
	Parameters() json.RawMessage
	// Execute 返回给模型看的结果文本；返回 error 时作为工具错误回传给模型，而不是中断循环。
	Execute(ctx context.Context, args json.RawMessage) (string, error)
}

// ToolFunc 把普通函数适配为 Tool。
type ToolFunc struct {
	ToolName        string
	ToolDescription string
	ToolParameters  json.RawMessage
	Func            func(ctx context.Context, args json.RawMessage) (string, error)
}

func (f *ToolFunc) Name() string                { return f.ToolName }
func (f *ToolFunc) Description() string         { return f.ToolDescription }
func (f *ToolFunc) Parameters() json.RawMessage { return f.ToolParameters }
func (f *ToolFunc) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	return f.Func(ctx, args)
}

// NewTool 快捷构造。
func NewTool(name, description string, parameters any, fn func(ctx context.Context, args json.RawMessage) (string, error)) *ToolFunc {
	var raw json.RawMessage
	if parameters != nil {
		b, err := json.Marshal(parameters)
		if err != nil {
			panic(fmt.Errorf("tool %s parameters: %w", name, err))
		}
		raw = b
	} else {
		raw = json.RawMessage(`{"type":"object","properties":{}}`)
	}
	return &ToolFunc{ToolName: name, ToolDescription: description, ToolParameters: raw, Func: fn}
}

// ToolDeclaration 下发给模型的工具描述（与具体厂商格式无关）。
type ToolDeclaration struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

// Registry 工具注册表：同名工具后注册覆盖先注册，并记录顺序以保证下发给模型的顺序稳定。
type Registry struct {
	order []string
	tools map[string]Tool
}

func NewRegistry(tools ...Tool) *Registry {
	r := &Registry{tools: map[string]Tool{}}
	for _, t := range tools {
		r.Register(t)
	}
	return r
}

func (r *Registry) Register(t Tool) {
	if t == nil || strings.TrimSpace(t.Name()) == "" {
		panic("harness: tool with empty name")
	}
	if _, exists := r.tools[t.Name()]; !exists {
		r.order = append(r.order, t.Name())
	}
	r.tools[t.Name()] = t
}

func (r *Registry) Get(name string) (Tool, bool) {
	t, ok := r.tools[name]
	return t, ok
}

func (r *Registry) Names() []string { return append([]string(nil), r.order...) }

func (r *Registry) Declarations() []ToolDeclaration {
	out := make([]ToolDeclaration, 0, len(r.order))
	for _, n := range r.order {
		t := r.tools[n]
		out = append(out, ToolDeclaration{Name: n, Description: t.Description(), Parameters: t.Parameters()})
	}
	return out
}

// PanicError 工具实现 panic 时由注册表恢复并包装，避免单个工具拖垮整个进程
// （思路来自 adk-go toolinternal.PanicError）。
type PanicError struct {
	Tool   string
	Reason string
	Stack  string
}

func (e *PanicError) Error() string {
	return fmt.Sprintf("panic in tool %q: %s", e.Tool, e.Reason)
}

// SafeExecute 恢复工具 panic 并统一返回文本结果。
func SafeExecute(ctx context.Context, t Tool, args json.RawMessage) (result string, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = &PanicError{Tool: t.Name(), Reason: fmt.Sprint(rec), Stack: string(debug.Stack())}
		}
	}()
	return t.Execute(ctx, args)
}
