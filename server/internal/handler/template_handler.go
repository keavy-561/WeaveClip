package handler

import (
	"errors"

	"github.com/gin-gonic/gin"

	"github.com/weaveclip/server/internal/service"
)

// TemplateHandler 云端模板 API：列表 / 创建自定义模板 / 删除自定义模板。
type TemplateHandler struct {
	templates *service.TemplateService
}

// NewTemplateHandler 创建模板处理器。
func NewTemplateHandler(templates *service.TemplateService) *TemplateHandler {
	return &TemplateHandler{templates: templates}
}

type CreateTemplateReq struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Prompt      string  `json:"prompt"`
	Category    string  `json:"category"`
	AspectRatio string  `json:"aspectRatio"`
	DurationSec float64 `json:"durationSec"`
	CoverURL    string  `json:"coverUrl"`
}

// List GET /api/templates
func (h *TemplateHandler) List(c *gin.Context) {
	list, err := h.templates.List(currentUserID(c))
	if err != nil {
		InternalError(c, "failed to list templates")
		return
	}
	OK(c, gin.H{"templates": list})
}

// Create POST /api/templates
func (h *TemplateHandler) Create(c *gin.Context) {
	var req CreateTemplateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	tpl, err := h.templates.Create(currentUserID(c), service.CreateTemplateInput{
		Title:       req.Title,
		Description: req.Description,
		Prompt:      req.Prompt,
		Category:    req.Category,
		AspectRatio: req.AspectRatio,
		DurationSec: req.DurationSec,
		CoverURL:    req.CoverURL,
	})
	if err != nil {
		if errors.Is(err, service.ErrTemplateInvalid) {
			Err(c, 400, "BAD_REQUEST", err.Error())
			return
		}
		InternalError(c, "failed to create template")
		return
	}
	Created(c, gin.H{"template": tpl})
}

// Delete DELETE /api/templates/:id
func (h *TemplateHandler) Delete(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	if err := h.templates.Delete(currentUserID(c), id); err != nil {
		if errors.Is(err, service.ErrTemplateNotFound) {
			NotFound(c, "template not found")
			return
		}
		InternalError(c, "failed to delete template")
		return
	}
	c.Status(204)
}
