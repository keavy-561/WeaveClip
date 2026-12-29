package harness

// 上下文工程：归一化（截断工具输出、清理孤儿结果）与压缩（摘要式 checkpoint）。
//
// 移植自 openai/codex（Apache-2.0）：
//   - codex-rs/core/src/context_manager/normalize.rs —— ensure_call_outputs_present / remove_orphan_outputs
//     的配对思想：每个 tool_call 必须有对应 tool 结果，没有 call 的结果要移除。
//   - codex-rs/utils/output-truncation/src/lib.rs —— 工具输出按字节预算“保留中间”截断，并附上截断说明。
//   - codex-rs/core/src/compact.rs + prompts/templates/compact/{prompt,summary_prefix}.md ——
//     超出预算时用一条用户消息请求模型生成 handoff summary，再用 SUMMARY_PREFIX 前缀替换历史。
// 与 codex 的差异：WeaveClip 不做 token 精确计数，用近似估算；摘要以 user 消息形式回填。

import (
	"context"
	"fmt"
	"strings"
	"unicode"
)

// SummarizationPrompt 上下文压缩提示词（原文来自 openai/codex，Apache-2.0）。
const SummarizationPrompt = `You are performing a CONTEXT CHECKPOINT COMPACTION. Create a handoff summary for another LLM that will resume the task.

Include:
- Current progress and key decisions made
- Important context, constraints, or user preferences
- What remains to be done (clear next steps)
- Any critical data, examples, or references needed to continue

Be concise, structured, and focused on helping the next LLM seamlessly to continue the work.`

// SummaryPrefix 摘要消息前缀（原文来自 openai/codex，Apache-2.0）。
const SummaryPrefix = "Another language model started to solve this problem and produced a summary of its thinking process. Use it to build on the work that has already been done and avoid duplicating work. Here is the summary produced by the other language model, use the information in this summary to assist with your own analysis:"

// ContextPolicy 上下文预算策略。
type ContextPolicy struct {
	// MaxToolOutputBytes 单个工具结果保留的最大字节数（超出按中间截断）。
	MaxToolOutputBytes int
	// CompactThresholdTokens 估算 token 数超过该值时触发压缩。
	CompactThresholdTokens int
	// KeepLastMessages 压缩时始终保留最近 N 条消息不参与摘要（保证当前回合的工具配对完整）。
	KeepLastMessages int
}

func DefaultContextPolicy() ContextPolicy {
	return ContextPolicy{MaxToolOutputBytes: 12 * 1024, CompactThresholdTokens: 60_000, KeepLastMessages: 6}
}

// EstimateTokens 近似 token 估算：ASCII 约 4 字符/token，CJK 等宽字符约 1 字符/token，工具调用按 JSON 长度折算。
func EstimateTokens(msgs []Message) int {
	total := 0
	for _, m := range msgs {
		total += estimateStringTokens(m.Content)
		for _, tc := range m.ToolCalls {
			total += estimateStringTokens(tc.Name) + len(tc.Arguments)/3
		}
		total += 4
	}
	return total
}

func estimateStringTokens(s string) int {
	ascii, wide := 0, 0
	for _, r := range s {
		if r > unicode.MaxASCII && unicode.Is(unicode.Han, r) || unicode.In(r, unicode.Hangul, unicode.Hiragana, unicode.Katakana) {
			wide++
		} else {
			ascii++
		}
	}
	return wide + (ascii+3)/4
}

// TruncateMiddle 保留首尾、截掉中间（对应 codex truncate_middle_chars）。
func TruncateMiddle(s string, limit int) string {
	if limit <= 0 || len(s) <= limit {
		return s
	}
	head := limit / 2
	tail := limit - head
	omitted := len(s) - limit
	marker := fmt.Sprintf("\n…[truncated %d bytes]…\n", omitted)
	if head+len(marker) >= len(s) {
		return s[:limit]
	}
	return s[:head] + marker + s[len(s)-tail:]
}

// Normalize 返回归一化后的消息副本：
//  1. 工具结果超过预算则中间截断并附说明；
//  2. 移除没有对应 assistant.tool_calls 的孤儿 tool 结果；
//  3. 为缺少结果的 tool_call 补上合成错误结果（避免厂商 API 拒绝请求）。
func Normalize(msgs []Message, policy ContextPolicy) []Message {
	out := make([]Message, 0, len(msgs))
	pending := map[string]bool{} // 有 call 无 result
	for _, m := range msgs {
		m.ToolCalls = append([]ToolCall(nil), m.ToolCalls...)
		if m.Role == RoleTool {
			if !pending[m.ToolCallID] {
				continue // 孤儿结果
			}
			delete(pending, m.ToolCallID)
			if policy.MaxToolOutputBytes > 0 && len(m.Content) > policy.MaxToolOutputBytes {
				m.Content = TruncateMiddle(m.Content, policy.MaxToolOutputBytes)
			}
		}
		if m.Role == RoleAssistant {
			for _, tc := range m.ToolCalls {
				pending[tc.ID] = true
			}
		}
		out = append(out, m)
	}
	// 补齐缺失结果（按原顺序插到最后一条 assistant 之后也可以；这里统一追加到末尾前）
	if len(pending) > 0 {
		for _, m := range out {
			if m.Role != RoleAssistant {
				continue
			}
			for _, tc := range m.ToolCalls {
				if pending[tc.ID] {
					out = append(out, ToolResult(tc, `{"error":"tool execution was interrupted; no result produced"}`, true))
					delete(pending, tc.ID)
				}
			}
		}
	}
	return out
}

// ShouldCompact 估算 token 超过阈值时返回 true。
func ShouldCompact(msgs []Message, policy ContextPolicy) bool {
	return policy.CompactThresholdTokens > 0 && EstimateTokens(msgs) > policy.CompactThresholdTokens
}

// Compact 用模型生成 handoff summary，替换 KeepLastMessages 之前的所有消息。
// 失败时返回错误，由调用方决定继续（不压缩）还是中止。
func Compact(ctx context.Context, llm LLM, msgs []Message, policy ContextPolicy) ([]Message, error) {
	if len(msgs) <= policy.KeepLastMessages {
		return msgs, nil
	}
	cut := len(msgs) - policy.KeepLastMessages
	// 不要在 assistant/tool 配对中间切开：向前找到第一条非 tool 消息
	for cut > 0 && msgs[cut].Role == RoleTool {
		cut--
	}
	if cut <= 0 {
		return msgs, nil
	}
	var b strings.Builder
	for _, m := range msgs[:cut] {
		switch m.Role {
		case RoleUser:
			b.WriteString("[user]\n" + m.Content + "\n\n")
		case RoleAssistant:
			b.WriteString("[assistant]\n" + m.Content + "\n")
			for _, tc := range m.ToolCalls {
				b.WriteString("[tool_call] " + tc.Name + " " + string(tc.Arguments) + "\n")
			}
			b.WriteString("\n")
		case RoleTool:
			b.WriteString("[tool_result] " + m.Name + "\n" + TruncateMiddle(m.Content, 2000) + "\n\n")
		}
	}
	summary, err := llm.CompleteText(ctx, SummarizationPrompt, b.String())
	if err != nil {
		return nil, fmt.Errorf("compact: %w", err)
	}
	if strings.TrimSpace(summary) == "" {
		return msgs, nil
	}
	out := make([]Message, 0, len(msgs)-cut+1)
	out = append(out, User(SummaryPrefix+"\n"+summary))
	out = append(out, msgs[cut:]...)
	return out, nil
}
