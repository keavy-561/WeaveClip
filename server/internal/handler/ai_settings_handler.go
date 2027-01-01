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

// saveAISettingsReq 保存请求。APIKey 必须单独声明：model.AISetting.APIKey 带 json:"-"，
// 直接 ShouldBindJSON 到模型会永远读不到密钥。
type saveAISettingsReq struct {
	Kind    string `json:"kind"`
	BaseURL string `json:"baseUrl"`
	APIKey  string `json:"apiKey"`
	Model   string `json:"model"`
}

func aiSettingsPayload(configured bool, row *model.AISetting) gin.H {
	out := gin.H{
		"configured": configured,
		"setting":    nil,
		"kind":       "",
		"baseUrl":    "",
		"apiKey":     "",
		"model":      "",
	}
	if !configured || row == nil {
		return out
	}
	out["setting"] = row
	out["kind"] = row.Kind
	out["baseUrl"] = row.BaseURL
	out["apiKey"] = row.APIKey
	out["model"] = row.Model
	return out
}

// Get GET /api/settings/ai —— 返回脱敏配置；未配置时 configured=false。
// 同时给出扁平字段，兼容 web/src/services/aiSettingsService.ts 的契约。
func (h *AISettingsHandler) Get(c *gin.Context) {
	row, ok := h.svc.Get(currentUserID(c))
	if !ok {
		c.JSON(http.StatusOK, aiSettingsPayload(false, nil))
		return
	}
	c.JSON(http.StatusOK, aiSettingsPayload(true, row))
}

// Save PUT /api/settings/ai —— body: {kind, baseUrl, apiKey?, model}；apiKey 留空表示沿用已保存密钥。
func (h *AISettingsHandler) Save(c *gin.Context) {
	var in saveAISettingsReq
	if err := c.ShouldBindJSON(&in); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	if err := h.svc.Save(currentUserID(c), model.AISetting{
		Kind: in.Kind, BaseURL: in.BaseURL, APIKey: in.APIKey, Model: in.Model,
	}); err != nil {
		if errors.Is(err, service.ErrAISettingInvalid) {
			BadRequest(c, "kind must be openai|anthropic, model and apiKey are required")
			return
		}
		InternalError(c, "failed to save ai settings")
		return
	}
	h.Get(c)
}
