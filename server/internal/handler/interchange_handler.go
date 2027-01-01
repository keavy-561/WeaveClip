package handler

import (
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/weaveclip/server/internal/service"
)

// InterchangeHandler OpenFilm Protocol 0.1 互通端点（WO16）。
type InterchangeHandler struct {
	interchange *service.InterchangeService
}

// NewInterchangeHandler 创建互通处理器。
func NewInterchangeHandler(interchange *service.InterchangeService) *InterchangeHandler {
	return &InterchangeHandler{interchange: interchange}
}

// respondInterchangeError 统一错误映射。
func respondInterchangeError(c *gin.Context, err error, action string) {
	switch {
	case errors.Is(err, service.ErrProjectNotFound):
		NotFound(c, "project not found")
	case errors.Is(err, service.ErrTimelineNotFound):
		NotFound(c, "timeline not found")
	case errors.Is(err, service.ErrInvalidInterchange), errors.Is(err, service.ErrInvalidTimeline),
		errors.Is(err, service.ErrInvalidUpload):
		BadRequest(c, err.Error())
	default:
		InternalError(c, action)
	}
}

// ImportOpenFilm POST /api/projects/:id/interchange/openfilm/import
// 请求体：OpenFilm 工程 zip（含 film.html 与媒体）或单个 film.html（text/html）。
// 该路由在 BodyLimit 中豁免（媒体在包内），此处自行限制 1GB。
func (h *InterchangeHandler) ImportOpenFilm(c *gin.Context) {
	projectID, ok := parseIDParam(c)
	if !ok {
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<30))
	if err != nil {
		BadRequest(c, "failed to read body: "+err.Error())
		return
	}
	result, err := h.interchange.ImportOpenFilm(projectID, currentUserID(c), body)
	if err != nil {
		respondInterchangeError(c, err, "failed to import openfilm project")
		return
	}
	OK(c, gin.H{"import": result})
}

// ExportOpenFilm POST /api/projects/:id/interchange/openfilm/export → 返回 zip。
func (h *InterchangeHandler) ExportOpenFilm(c *gin.Context) {
	projectID, ok := parseIDParam(c)
	if !ok {
		return
	}
	result, err := h.interchange.ExportOpenFilm(projectID, currentUserID(c))
	if err != nil {
		respondInterchangeError(c, err, "failed to export openfilm project")
		return
	}
	c.Header("Content-Disposition", `attachment; filename="`+result.FileName+`"`)
	if len(result.Warnings) > 0 {
		c.Header("X-WeaveClip-Warnings", fmt.Sprintf("%d", len(result.Warnings)))
	}
	c.Data(http.StatusOK, "application/zip", result.Zip)
}
