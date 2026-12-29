package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/service"
)

// AISettingsHandler BYOK：用户自定义模型服务（OpenAI 兼容 / Anthropic）。
type AISettingsHandler struct {
	svc *service.AISettingsService
}

func NewAISettingsHandler(svc *service.AISettingsService) *AISettingsHandler {
	return &AISettingsHandler{svc: svc}
}

// Get GET /api/settings/ai —— 返回脱敏配置；未配置时 configured=false。
func (h *AISettingsHandler) Get(c *gin.Context) {
	row, ok := h.svc.Get(currentUserID(c))
	if !ok {
		c.JSON(http.StatusOK, gin.H{"configured": false, "setting": nil})
		return
	}
	c.JSON(http.StatusOK, gin.H{"configured": true, "setting": row})
}

// Save PUT /api/settings/ai —— body: {kind, baseUrl, apiKey?, model}；apiKey 留空表示沿用已保存密钥。
func (h *AISettingsHandler) Save(c *gin.Context) {
	var in model.AISetting
	if err := c.ShouldBindJSON(&in); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	in.UserID = 0
	if err := h.svc.Save(currentUserID(c), in); err != nil {
		if errors.Is(err, service.ErrAISettingInvalid) {
			BadRequest(c, "kind must be openai|anthropic, model and apiKey are required")
			return
		}
		InternalError(c, "failed to save ai settings")
		return
	}
	h.Get(c)
}
