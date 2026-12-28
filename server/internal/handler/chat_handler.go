package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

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
	var result *service.ChatResult
	var err error
	// 直接流式调用 ChatWithOptions 的流式版本：真实模型逐 token 回调，不再伪造 time.Sleep 分片
	result, err = h.chats.ChatStreamWithOptions(c.Request.Context(), projectID, currentUserID(c), req.Message, req.SelectedClipID, req.DryRun, func(text string) error {
		if !send("delta", gin.H{"type": "delta", "content": text}) {
			return io.ErrClosedPipe
		}
		return nil
	})
	if err != nil {
		if c.Request.Context().Err() != nil {
			return // 客户端已断开
		}
		send("error", gin.H{"type": "error", "message": publicChatError(err)})
		return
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

func publicChatError(err error) string {
	if errors.Is(err, service.ErrProjectNotFound) {
		return "project not found"
	}
	if errors.Is(err, service.ErrTimelineNotFound) {
		return "project has no timeline yet, generate or create one first"
	}
	return "AI 剪辑处理失败，请稍后重试或检查模型配置"
}
