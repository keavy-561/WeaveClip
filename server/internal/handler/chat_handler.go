package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/weaveclip/server/internal/service"
)

// ChatHandler 对话式编辑端点（工单 B13）。
type ChatHandler struct {
	chats *service.ChatService
}

// NewChatHandler 创建对话编辑处理器。
func NewChatHandler(chats *service.ChatService) *ChatHandler {
	return &ChatHandler{chats: chats}
}

type ChatRequest struct {
	Message        string `json:"message" binding:"required"`
	SelectedClipID string `json:"selectedClipId"`
	// DryRun 为 true 时只返回修改操作与预览，不持久化时间线（配合前端修改单确认机制）
	DryRun bool `json:"dryRun"`
	// Stream 为 true（或请求头 Accept 含 text/event-stream）时以 SSE 分片流式返回回复与修改操作
	Stream bool `json:"stream"`
}

// Chat POST /api/projects/:id/chat
func (h *ChatHandler) Chat(c *gin.Context) {
	projectID, ok := parseIDParam(c)
	if !ok {
		return
	}
	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	if req.Stream || strings.Contains(c.GetHeader("Accept"), "text/event-stream") {
		h.chatStream(c, projectID, req)
		return
	}
	result, err := h.chats.ChatWithOptions(projectID, currentUserID(c), req.Message, req.SelectedClipID, req.DryRun)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrProjectNotFound):
			NotFound(c, "project not found")
		case errors.Is(err, service.ErrTimelineNotFound):
			BadRequest(c, "project has no timeline yet, generate or create one first")
		default:
			InternalError(c, "failed to process chat edit")
		}
		return
	}
	resp := gin.H{"message": result.Reply, "operations": result.Operations}
	if result.Timeline != nil && !req.DryRun {
		resp["timeline"] = gin.H{
			"version":      result.Timeline.Version,
			"timelineJson": result.Timeline.TimelineJSON,
		}
	}
	OK(c, resp)
}

// chatStream 以 SSE 形式输出：status（开始）→ delta（回复增量）→ result（完整操作与消息）→ done。
// 修改单仍在 dryRun 下由前端确认后保存，SSE 只改变传输方式，不改变持久化语义。
func (h *ChatHandler) chatStream(c *gin.Context, projectID uint, req ChatRequest) {
	w := c.Writer
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)

	send := func(event string, payload any) bool {
		raw, err := json.Marshal(payload)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, raw); err != nil {
			return false
		}
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
		return true
	}

	if !send("status", gin.H{"type": "status", "stage": "analyzing"}) {
		return
	}
	result, err := h.chats.ChatWithOptions(projectID, currentUserID(c), req.Message, req.SelectedClipID, req.DryRun)
	if err != nil {
		msg := "failed to process chat edit"
		if errors.Is(err, service.ErrProjectNotFound) {
			msg = "project not found"
		} else if errors.Is(err, service.ErrTimelineNotFound) {
			msg = "project has no timeline yet, generate or create one first"
		}
		send("error", gin.H{"type": "error", "message": msg})
		return
	}

	runes := []rune(result.Reply)
	const step = 8
	for i := 0; i < len(runes); i += step {
		select {
		case <-c.Request.Context().Done():
			return
		default:
		}
		end := i + step
		if end > len(runes) {
			end = len(runes)
		}
		if !send("delta", gin.H{"type": "delta", "content": string(runes[i:end])}) {
			return
		}
		// 轻微 pacing 让前端逐字流式渲染在本地与高速内网下同样可见（总耗时受控在 1.5s 内）
		if len(runes) > step {
			pause := 20 * time.Millisecond
			maxTotal := 1500 * time.Millisecond
			n := time.Duration((len(runes) + step - 1) / step)
			if n > 0 && maxTotal/n < pause {
				pause = maxTotal / n
			}
			time.Sleep(pause)
		}
	}

	resultEvent := gin.H{"type": "result", "message": result.Reply, "operations": result.Operations}
	if result.Timeline != nil && !req.DryRun {
		resultEvent["timeline"] = gin.H{
			"version":      result.Timeline.Version,
			"timelineJson": result.Timeline.TimelineJSON,
		}
	}
	send("result", resultEvent)
	send("done", gin.H{"type": "done"})
}
