package handler

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/weaveclip/server/internal/render"
	"github.com/weaveclip/server/internal/service"
	"github.com/weaveclip/server/internal/storage"
)

// RenderHandler 渲染导出端点（工单 B18）。
type RenderHandler struct {
	renders *service.RenderService
	store   storage.Storage
}

// NewRenderHandler 创建渲染处理器。
func NewRenderHandler(renders *service.RenderService, store storage.Storage) *RenderHandler {
	return &RenderHandler{renders: renders, store: store}
}

type StartRenderReq struct {
	Format     string `json:"format"`
	Resolution string `json:"resolution"`
	FPS        int    `json:"fps"`
	Quality    string `json:"quality"`
	// Mode 渲染引擎：fast（默认，Go+FFmpeg）| effects（OpenFilm 浏览器逐帧，WO17）
	Mode string `json:"mode"`
}

// Start POST /api/projects/:id/render
func (h *RenderHandler) Start(c *gin.Context) {
	projectID, ok := parseIDParam(c)
	if !ok {
		return
	}
	var req StartRenderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	render, err := h.renders.StartRender(projectID, currentUserID(c), req.Format, req.Resolution, req.FPS, req.Quality, req.Mode)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrProjectNotFound):
			NotFound(c, "project not found")
		case errors.Is(err, service.ErrTimelineNotFound):
			BadRequest(c, "project has no timeline to render")
		case errors.Is(err, service.ErrUnsupportedRenderFormat):
			BadRequest(c, "unsupported format: only mp4, mov, webm are supported")
		case errors.Is(err, service.ErrUnsupportedRenderMode):
			BadRequest(c, "unsupported mode: only fast and effects are supported")
		case errors.Is(err, service.ErrEffectsUnavailable):
			Err(c, http.StatusServiceUnavailable, "EFFECTS_RENDERER_UNAVAILABLE", err.Error())
		default:
			InternalError(c, "failed to start render")
		}
		return
	}
	Created(c, gin.H{"renderId": render.ID, "status": render.Status})
}

// Get GET /api/renders/:id
func (h *RenderHandler) Get(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	render, err := h.renders.GetRender(id, currentUserID(c))
	if err != nil {
		if errors.Is(err, service.ErrTaskNotFound) {
			NotFound(c, "render not found")
			return
		}
		InternalError(c, "failed to get render")
		return
	}
	// 现签下载 URL：落库的 24h 预签名会过期，completed 状态每次 GET 重新签发短时效地址（工单 WO8-20）
	if render.Status == "completed" && h.store != nil {
		key := fmt.Sprintf("renders/%d%s", render.ID, renderExt(render.Format))
		if url, signErr := h.store.PresignGet(c.Request.Context(), key, time.Hour); signErr == nil {
			render.DownloadURL = url
		}
	}
	resp := gin.H{
		"renderId":   render.ID,
		"projectId":  render.ProjectID,
		"status":     render.Status,
		"progress":   render.Progress,
		"format":     render.Format,
		"resolution": render.Resolution,
		"fps":        render.FPS,
	}
	if render.DownloadURL != "" {
		resp["downloadUrl"] = render.DownloadURL
	}
	if render.Status == "completed" {
		resp["downloadPath"] = fmt.Sprintf("/api/renders/%d/download", render.ID)
	}
	if render.Error != "" {
		resp["error"] = render.Error
	}
	OK(c, resp)
}

// Download GET /api/renders/:id/download
// 服务端从对象存储读取成片流转发给浏览器：避免 Docker 内网 MinIO 域名浏览器不可达、
// 跨域限制以及预签名链接过期问题，同时复用 JWT 鉴权与属主校验。
func (h *RenderHandler) Download(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	render, err := h.renders.GetRender(id, currentUserID(c))
	if err != nil {
		NotFound(c, "render not found")
		return
	}
	if render.Status != "completed" {
		Conflict(c, "render is not completed yet")
		return
	}
	if h.store == nil {
		InternalError(c, "storage not configured")
		return
	}
	ext := renderExt(render.Format)
	contentType := renderMIME(render.Format)
	key := fmt.Sprintf("renders/%d%s", id, ext)
	_, size, existErr := h.store.Exists(c.Request.Context(), key)
	if (existErr != nil || size <= 0) && ext != ".mp4" {
		// 兼容早期固定写 renders/<id>.mp4 的历史产物
		legacyKey := fmt.Sprintf("renders/%d.mp4", id)
		if _, lsize, lerr := h.store.Exists(c.Request.Context(), legacyKey); lerr == nil && lsize > 0 {
			key, size, ext, contentType = legacyKey, lsize, ".mp4", "video/mp4"
			existErr = nil
		}
	}
	if existErr != nil {
		InternalError(c, "failed to check render file in storage")
		return
	}
	if size <= 0 {
		NotFound(c, "render file not found in storage")
		return
	}
	obj, err := h.store.Get(c.Request.Context(), key)
	if err != nil {
		NotFound(c, "render file not found in storage")
		return
	}
	defer obj.Close()
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"weaveclip-%d%s\"", id, ext))
	c.Header("Content-Length", fmt.Sprintf("%d", size))
	c.Header("Content-Type", contentType)
	c.Status(http.StatusOK)
	if _, copyErr := io.Copy(c.Writer, obj); copyErr != nil {
		log.Printf("render download stream interrupted (render_id=%d): %v", id, copyErr)
	}
}

func renderExt(format string) string {
	_, ext, _, err := render.FormatInfo(format)
	if err != nil {
		return ".mp4"
	}
	return ext
}

func renderMIME(format string) string {
	_, _, mimeType, err := render.FormatInfo(format)
	if err != nil {
		return "video/mp4"
	}
	return mimeType
}
