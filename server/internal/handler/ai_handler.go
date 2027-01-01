package handler

import (
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/weaveclip/server/internal/ai"
)

// AIHandler 项目无关的 AI 辅助能力（如四幕大纲创作）。
type AIHandler struct {
	llm ai.LLMClient
	// llmResolver 按用户解析 BYOK 模型（返回 nil 时回退 h.llm）
	llmResolver func(userID uint) ai.LLMClient
}

// NewAIHandler 创建 AI 辅助 handler。
func NewAIHandler(llm ai.LLMClient) *AIHandler {
	return &AIHandler{llm: llm}
}

// SetLLMResolver 注入按用户解析的 BYOK 模型（/ai/outline 使用）。
func (h *AIHandler) SetLLMResolver(fn func(userID uint) ai.LLMClient) {
	h.llmResolver = fn
}

// llmFor 返回本次请求使用的模型：优先用户 BYOK，其次服务端全局配置。
func (h *AIHandler) llmFor(userID uint) ai.LLMClient {
	if h.llmResolver != nil {
		if l := h.llmResolver(userID); l != nil {
			return l
		}
	}
	return h.llm
}

type outlineReq struct {
	Prompt      string  `json:"prompt" binding:"required"`
	Ratio       string  `json:"ratio"`
	DurationSec float64 `json:"durationSec"`
	Style       string  `json:"style"`
	Language    string  `json:"language"`
}

type outlineScene struct {
	Title       string  `json:"title"`
	Summary     string  `json:"summary"`
	Visual      string  `json:"visual"`
	DurationSec float64 `json:"durationSec"`
}

type outlineResp struct {
	Title  string         `json:"title"`
	Scenes []outlineScene `json:"scenes"`
	Source string         `json:"source"`
}

func heuristicOutline(req outlineReq) outlineResp {
	total := req.DurationSec
	if total <= 0 {
		total = 30
	}
	english := strings.HasPrefix(strings.ToLower(strings.TrimSpace(req.Language)), "en")
	weights := []float64{0.22, 0.28, 0.3, 0.2}
	acts := []struct{ title, focus string }{
		{"第一幕 · 开场钩子", "黄金前 3 秒建立视觉与情绪锚点"},
		{"第二幕 · 氛围铺陈", "展开主体场景与细节，交代叙事背景"},
		{"第三幕 · 情绪高潮", "强化节奏与高光瞬间，释放核心看点"},
		{"第四幕 · 收束留白", "回落节奏并留下记忆点收尾"},
	}
	style := req.Style
	if english {
		acts = []struct{ title, focus string }{
			{"Act 1 · Hook", "Establish a strong visual and emotional hook in the first 3 seconds"},
			{"Act 2 · Build", "Expand the core scene and details to set the narrative context"},
			{"Act 3 · Climax", "Raise the pacing and land the highlight moment"},
			{"Act 4 · Resolve", "Ease the rhythm and close on a memorable image"},
		}
		if style == "" {
			style = "natural and fluid"
		}
	} else if style == "" {
		style = "自然流畅"
	}
	scenes := make([]outlineScene, 0, 4)
	brief := strings.TrimSpace(req.Prompt)
	runes := []rune(brief)
	if len(runes) > 36 {
		runes = append(runes[:36], '…')
	}
	brief = string(runes)
	for i := 0; i < 4; i++ {
		var summary string
		if english {
			summary = fmt.Sprintf("For “%s”: %s. Style: %s, keeping a coherent narrative arc.", brief, acts[i].focus, style)
		} else {
			summary = fmt.Sprintf("围绕「%s」%s。整体贴合%s风格，保持画面叙事连贯。", brief, acts[i].focus, style)
		}
		visualLine := fmt.Sprintf("画幅 %s · 本幕时长 %.1f 秒", req.Ratio, round1(total*weights[i]))
		if english {
			visualLine = fmt.Sprintf("Aspect %s · %.1f sec for this act", req.Ratio, round1(total*weights[i]))
		}
		scenes = append(scenes, outlineScene{
			Title:       acts[i].title,
			Summary:     summary,
			Visual:      visualLine,
			DurationSec: round1(total * weights[i]),
		})
	}
	title := brief
	if title == "" {
		if english {
			title = "AI Short Film"
		} else {
			title = "AI 创作短片"
		}
	}
	return outlineResp{Title: title, Scenes: scenes, Source: "heuristic"}
}

// Outline POST /api/ai/outline —— 四幕大纲生成（LLM 可用时调真实 LLM，无 Key 时明确返回启发式结果）。
func (h *AIHandler) Outline(c *gin.Context) {
	var req outlineReq
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "prompt is required")
		return
	}
	if strings.TrimSpace(req.Prompt) == "" {
		BadRequest(c, "prompt must not be empty")
		return
	}
	if req.Ratio == "" {
		req.Ratio = "16:9"
	}
	llm := h.llmFor(currentUserID(c))
	if llm == nil {
		c.JSON(200, heuristicOutline(req))
		return
	}
	if _, isMock := llm.(*ai.MockLLM); isMock {
		c.JSON(200, heuristicOutline(req))
		return
	}
	dur := req.DurationSec
	if dur <= 0 {
		dur = 30
	}
	langRule := "用与用户输入相同的语言输出。"
	if strings.HasPrefix(strings.ToLower(req.Language), "en") {
		langRule = "Write titles, summaries and visual descriptions in English."
	}
	system := `你是专业短片导演与剪辑师。根据用户的创作需求输出四幕结构 JSON，严格如下格式：
{"title":"短片标题","scenes":[{"title":"第一幕标题","summary":"这一幕的内容与情绪描述","visual":"镜头/画面/节奏建议","durationSec":6.6}]}
要求：必须恰好 4 个场景，构成起承转合，durationSec 之和等于用户指定总时长。` + langRule
	user := fmt.Sprintf("创作需求：%s\n画幅：%s\n总时长：%.1f 秒\n风格：%s", req.Prompt, req.Ratio, dur, req.Style)
	var out outlineResp
	if err := ai.CompleteJSON(c.Request.Context(), llm, system, user, &out); err != nil {
		c.JSON(502, gin.H{"error": "LLM returned invalid outline JSON"})
		return
	}
	if len(out.Scenes) == 0 {
		c.JSON(502, gin.H{"error": "LLM returned empty outline scenes"})
		return
	}
	for len(out.Scenes) < 4 {
		out.Scenes = append(out.Scenes, out.Scenes[len(out.Scenes)-1])
	}
	out.Scenes = out.Scenes[:4]
	if out.Title == "" {
		out.Title = strings.TrimSpace(req.Prompt)
	}
	sum := 0.0
	for i := range out.Scenes {
		if out.Scenes[i].DurationSec < 0 {
			out.Scenes[i].DurationSec = 0
		}
		sum += out.Scenes[i].DurationSec
	}
	acc := 0.0
	for i := 0; i < 4; i++ {
		if sum > 0 && i < 3 {
			d := round1(out.Scenes[i].DurationSec / sum * dur)
			out.Scenes[i].DurationSec = d
			acc += d
		} else if i == 3 {
			out.Scenes[i].DurationSec = round1(dur - acc)
		}
	}
	out.Source = "llm"
	c.JSON(200, out)
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}
