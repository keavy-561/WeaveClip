package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/weaveclip/server/internal/repository"
	"github.com/weaveclip/server/internal/service"
)

func newTemplateTestRouter(uid uint) *gin.Engine {
	gin.SetMode(gin.TestMode)
	repository.ResetMockTemplateStore()
	svc := service.NewTemplateService(repository.NewMockTemplateRepo())
	if err := svc.SeedBuiltin(); err != nil {
		panic(err)
	}
	h := NewTemplateHandler(svc)
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("user_id", uid); c.Next() })
	r.GET("/api/templates", h.List)
	r.POST("/api/templates", h.Create)
	r.DELETE("/api/templates/:id", h.Delete)
	return r
}

func TestTemplateHandler_CRUD(t *testing.T) {
	r := newTemplateTestRouter(42)

	// 列表：至少包含全部内置模板且字段完整
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/templates", nil))
	if w.Code != 200 {
		t.Fatalf("list status=%d body=%s", w.Code, w.Body.String())
	}
	var listResp struct {
		Templates []struct {
			ID        uint   `json:"id"`
			Title     string `json:"title"`
			Prompt    string `json:"prompt"`
			CoverURL  string `json:"coverUrl"`
			Builtin   bool   `json:"builtin"`
			SortOrder int    `json:"sortOrder"`
		} `json:"templates"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Templates) != len(service.BuiltinTemplates()) {
		t.Fatalf("expected %d builtin templates, got %d", len(service.BuiltinTemplates()), len(listResp.Templates))
	}
	for _, tp := range listResp.Templates {
		if tp.ID == 0 || tp.Title == "" || tp.Prompt == "" || !tp.Builtin {
			t.Fatalf("incomplete template: %+v", tp)
		}
	}

	// 创建：非法 body / 缺字段 → 400
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/templates", bytes.NewReader([]byte(`{bad`))))
	if w.Code != 400 {
		t.Fatalf("invalid json expected 400, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/templates", bytes.NewReader([]byte(`{"title":"只有标题"}`))))
	if w.Code != 400 {
		t.Fatalf("missing prompt expected 400, got %d body=%s", w.Code, w.Body.String())
	}

	// 创建：合法 → 201
	w = httptest.NewRecorder()
	body := `{"title":"我的转场","prompt":"用节奏转场剪我的素材","aspectRatio":"9:16","durationSec":20,"coverUrl":"/samples/city.jpg"}`
	req := httptest.NewRequest(http.MethodPost, "/api/templates", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != 201 {
		t.Fatalf("create expected 201, got %d body=%s", w.Code, w.Body.String())
	}
	var created struct {
		Template struct {
			ID     uint   `json:"id"`
			Title  string `json:"title"`
			Prompt string `json:"prompt"`
		} `json:"template"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Template.ID == 0 || created.Template.Title != "我的转场" {
		t.Fatalf("unexpected create response: %s", w.Body.String())
	}

	// 删内置模板 → 404
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/templates/%d", listResp.Templates[0].ID), nil))
	if w.Code != 404 {
		t.Fatalf("delete builtin expected 404, got %d", w.Code)
	}
	// 删自建模板 → 204
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/templates/%d", created.Template.ID), nil))
	if w.Code != 204 {
		t.Fatalf("delete custom expected 204, got %d body=%s", w.Code, w.Body.String())
	}
	// 再删 → 404；非法 id → 400
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/templates/%d", created.Template.ID), nil))
	if w.Code != 404 {
		t.Fatalf("re-delete expected 404, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/templates/abc", nil))
	if w.Code != 400 {
		t.Fatalf("bad id expected 400, got %d", w.Code)
	}
}
