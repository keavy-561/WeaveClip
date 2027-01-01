package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/weaveclip/server/internal/service"
)

func TestAISettingsHandler_SaveBindsAPIKeyAndReturnsFlatShape(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewAISettingsHandler(service.NewAISettingsService(func() *gorm.DB { return nil }))

	body, _ := json.Marshal(map[string]any{
		"kind": "openai", "baseUrl": "https://api.example.com/v1",
		"apiKey": "sk-1234567890abcd", "model": "gpt-x",
	})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/settings/ai", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", uint(3))
	h.Save(c)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, true, resp["configured"])
	assert.Equal(t, "openai", resp["kind"])
	assert.Equal(t, "https://api.example.com/v1", resp["baseUrl"])
	assert.Equal(t, "gpt-x", resp["model"])
	assert.Equal(t, "sk-123…", resp["apiKey"])
	setting, ok := resp["setting"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "gpt-x", setting["model"])

	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/settings/ai", nil)
	c.Set("user_id", uint(3))
	h.Get(c)
	require.Equal(t, http.StatusOK, w.Code)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "openai", resp["kind"])
	assert.Equal(t, "sk-123…", resp["apiKey"])
}

func TestAISettingsHandler_SaveWithoutAPIKeyRejectedOnFirstWrite(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewAISettingsHandler(service.NewAISettingsService(func() *gorm.DB { return nil }))
	body, _ := json.Marshal(map[string]any{"kind": "openai", "model": "gpt-x"})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/settings/ai", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", uint(9))
	h.Save(c)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}
