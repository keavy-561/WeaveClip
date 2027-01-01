package service

// 对话编辑的 Agent Harness 接入：把“查看时间线 / 查看素材 / 提交修改操作”暴露为工具，
// 由模型通过 tool calling 多轮完成，而不是一次性吐出大段 JSON。
// 循环、上下文压缩、工具注册见 internal/harness。

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/weaveclip/server/internal/ai"
	"github.com/weaveclip/server/internal/harness"
	"github.com/weaveclip/server/internal/model"
)

// harnessChatSystem Agent 对话编辑的系统提示词。操作类型说明与 ai.ChatSystem 保持一致。
const harnessChatSystem = `你是视频时间线对话编辑器。你可以调用工具完成编辑：
- timeline_get：查看当前时间线（轨道、片段、字幕）。
- assets_list：查看项目素材（含时长、分辨率）。
- timeline_apply_operations：提交一组修改操作；只有校验通过才会生效，失败时会返回原因，请修正后再试。
操作类型：
{"type":"replace","clipId":"c1","assetId":"3"} 替换片段素材；
{"type":"trim","clipId":"c1","trimIn":1,"trimOut":4} 修剪源素材区间（秒）；
{"type":"delete","clipId":"c1"} 删除片段；
{"type":"reorder","clipId":"c1","newIndex":0} 在轨道内移动到指定下标；
{"type":"add_caption","caption":"文本","start":0,"end":3} 添加字幕（也可带 clipId 对齐片段）；
{"type":"change_music","assetId":"5"} 更换背景音乐；
{"type":"change_speed","clipId":"c1","speed":1.5} 设置倍速；
{"type":"change_volume","clipId":"c1","volume":0.6} 设置音量；
{"type":"adjust_color","clipId":"c1","brightness":10,"contrast":-5} 调色；
{"type":"set_transition","clipId":"c1","transition":"fade"} 设置转场；
{"type":"add_clip","assetId":"2","duration":5} 追加素材片段。
规则：
1. 不确定时间线现状时先调用 timeline_get，不要凭空猜测 clipId。
2. 用户只想闲聊或询问时直接用文字回答，不要调用工具。
3. 修改完成后用一句简短的中文说明你做了什么；没有修改时说明原因。`

// HarnessAgentConfig 控制 Agent 对话的可选参数（测试可注入假模型）。
type HarnessAgentConfig struct {
	LLM        harness.LLM
	MaxTurns   int
	OnEvent    func(harness.Event)
	SystemHint string // 追加到系统提示词末尾（如当前选中片段）
}

// NewHarnessAgent 构建绑定到当前时间线副本的工具集。working 指针在工具内部被顺序修改，
// 返回的 applied 收集本次所有已生效的操作。
func NewHarnessAgent(cfg HarnessAgentConfig, working *ai.DSLTimeline, assets []model.Asset) (*harness.Agent, *[]ai.Operation) {
	applied := &[]ai.Operation{}
	reg := harness.NewRegistry()

	reg.Register(harness.NewTool("timeline_get", "返回当前时间线 JSON（轨道、片段、字幕），用于了解剪辑现状。", nil,
		func(_ context.Context, _ json.RawMessage) (string, error) {
			raw, err := json.Marshal(working)
			if err != nil {
				return "", err
			}
			return string(raw), nil
		}))

	reg.Register(harness.NewTool("assets_list", "返回项目素材列表（id、名称、时长、分辨率、类型）。", nil,
		func(_ context.Context, _ json.RawMessage) (string, error) {
			raw, err := json.Marshal(ai.SummarizeAssets(assets))
			if err != nil {
				return "", err
			}
			return string(raw), nil
		}))

	reg.Register(harness.NewTool("timeline_apply_operations",
		"提交修改操作数组。每个操作带 type 字段；校验失败会返回 error 与原因，不会生效。",
		map[string]any{
			"type": "object",
			"properties": map[string]any{
				"operations": map[string]any{
					"type":        "array",
					"description": "按顺序执行的操作列表",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"type":       map[string]any{"type": "string", "enum": []string{"replace", "trim", "delete", "reorder", "add_caption", "change_music", "change_speed", "change_volume", "adjust_color", "set_transition", "add_clip"}},
							"clipId":     map[string]any{"type": "string"},
							"assetId":    map[string]any{"type": "string"},
							"trimIn":     map[string]any{"type": "number"},
							"trimOut":    map[string]any{"type": "number"},
							"newIndex":   map[string]any{"type": "integer"},
							"caption":    map[string]any{"type": "string"},
							"start":      map[string]any{"type": "number"},
							"end":        map[string]any{"type": "number"},
							"speed":      map[string]any{"type": "number"},
							"volume":     map[string]any{"type": "number"},
							"brightness": map[string]any{"type": "number"},
							"contrast":   map[string]any{"type": "number"},
							"transition": map[string]any{"type": "string"},
							"duration":   map[string]any{"type": "number"},
							"trackId":    map[string]any{"type": "string"},
						},
						"required": []string{"type"},
					},
				},
			},
			"required": []string{"operations"},
		},
		func(_ context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Operations []ai.Operation `json:"operations"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("invalid arguments: %w", err)
			}
			if len(in.Operations) == 0 {
				return "", fmt.Errorf("operations is empty")
			}
			next, err := ai.ApplyOperations(working, in.Operations)
			if err != nil {
				return "", err
			}
			if err := next.Validate(); err != nil {
				return "", fmt.Errorf("timeline invalid after operations: %w", err)
			}
			// 生效：替换工作副本内容
			*working = *next
			*applied = append(*applied, in.Operations...)
			out, _ := json.Marshal(map[string]any{"ok": true, "applied": len(in.Operations)})
			return string(out), nil
		}))

	system := harnessChatSystem
	if strings.TrimSpace(cfg.SystemHint) != "" {
		system += "\n\n" + strings.TrimSpace(cfg.SystemHint)
	}
	agent := harness.NewAgent(cfg.LLM, harness.AgentConfig{System: system, Tools: reg, MaxTurns: cfg.MaxTurns, OnEvent: cfg.OnEvent})
	return agent, applied
}

// runHarnessChat 执行一次 Agent 对话，返回给用户看的回复与已生效操作。
// 流式文本：模型每一轮的文字增量都会推给 onDelta（与 pi 的做法一致），最终 Reply 为全部文字拼接。
func runHarnessChat(ctx context.Context, agent *harness.Agent, applied *[]ai.Operation, message, selectedClipID string, onDelta func(string) error) (*ai.ChatAgentOutput, error) {
	prompt := message
	if selectedClipID != "" {
		prompt = fmt.Sprintf("%s\n\n(当前用户选中的片段 ID: %s)", message, selectedClipID)
	}
	var texts []string
	// Agent 的事件回调在 NewHarnessAgent 中可为空；这里统一接管以推送文本增量
	agent.SetOnEvent(func(e harness.Event) {
		if e.Type == harness.EventTextDelta && onDelta != nil {
			_ = onDelta(e.Delta)
		}
	})
	res, err := agent.Run(ctx, nil, harness.User(prompt))
	if err != nil {
		return nil, fmt.Errorf("agent chat: %w", err)
	}
	for _, m := range res.Messages {
		if m.Role == harness.RoleAssistant && strings.TrimSpace(m.Content) != "" {
			texts = append(texts, strings.TrimSpace(m.Content))
		}
	}
	out := &ai.ChatAgentOutput{Message: strings.Join(texts, "\n"), Operations: *applied}
	if out.Operations == nil {
		out.Operations = []ai.Operation{}
	}
	if strings.TrimSpace(out.Message) == "" && len(out.Operations) > 0 {
		out.Message = fmt.Sprintf("已应用 %d 项修改。", len(out.Operations))
	}
	return out, nil
}
