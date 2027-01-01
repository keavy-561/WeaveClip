package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/weaveclip/server/internal/ai"
	"github.com/weaveclip/server/internal/model"
	"github.com/weaveclip/server/internal/repository"
	"github.com/weaveclip/server/internal/service"
)

type stubOutlineLLM struct {
	reply string
	err   error
}

func (s *stubOutlineLLM) Complete(ctx context.Context, system string, messages []ai.Message) (string, error) {
	return s.reply, s.err
}

func TestOutlineHandlerLLMPathAndMockFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	llm := &stubOutlineLLM{reply: "```json\n{\"title\":\"夜行东京\",\"scenes\":[{\"title\":\"雨夜开场\",\"summary\":\"霓虹积水\",\"visual\":\"低角度推镜\",\"durationSec\":5},{\"title\":\"街角拉面\",\"summary\":\"热气升腾\",\"visual\":\"特写\",\"durationSec\":10},{\"title\":\"人潮涌动的十字路口\",\"summary\":\"穿行人流\",\"visual\":\"手持跟拍\",\"durationSec\":10},{\"title\":\"富士山下晨光\",\"summary\":\"天亮治愈\",\"visual\":\"航拍拉远\",\"durationSec\":5}]}\n```"}
	h := NewAIHandler(llm)
	r := gin.New()
	r.POST("/outline", h.Outline)

	body := []byte(`{"prompt":"东京雨夜","ratio":"16:9","durationSec":40,"style":"电影感"}`)
	req := httptest.NewRequest(http.MethodPost, "/outline", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	var out outlineResp
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Source != "llm" || len(out.Scenes) != 4 || out.Title != "夜行东京" {
		t.Fatalf("unexpected outline response: %+v", out)
	}
	sum := 0.0
	for _, sc := range out.Scenes {
		sum += sc.DurationSec
	}
	if sum < 39.9 || sum > 40.1 {
		t.Fatalf("scene durations should sum to 40, got %.2f", sum)
	}

	// 无 Key 的 MockLLM：走启发式并明确 source=heuristic，内容来自用户 prompt
	mh := NewAIHandler(ai.NewMockLLM())
	r2 := gin.New()
	r2.POST("/outline", mh.Outline)
	w2 := httptest.NewRecorder()
	r2.ServeHTTP(w2, httptest.NewRequest(http.MethodPost, "/outline", bytes.NewReader(body)))
	var hOut outlineResp
	if err := json.Unmarshal(w2.Body.Bytes(), &hOut); err != nil {
		t.Fatal(err)
	}
	if hOut.Source != "heuristic" || len(hOut.Scenes) != 4 {
		t.Fatalf("expected heuristic 4 scenes, got %+v", hOut)
	}

	// 配置 LLM 但返回非法 JSON：返回 502 而非伪造成功
	badH := NewAIHandler(&stubOutlineLLM{reply: "not json"})
	r3 := gin.New()
	r3.POST("/outline", badH.Outline)
	w3 := httptest.NewRecorder()
	r3.ServeHTTP(w3, httptest.NewRequest(http.MethodPost, "/outline", bytes.NewReader(body)))
	if w3.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 on invalid LLM output, got %d", w3.Code)
	}
}

func TestAssetStreamProxyAndOwnership(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mediaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte("FAKEVIDEOBYTES"))
	}))
	defer mediaSrv.Close()

	repository.ResetMockProjectStore()
	projRepo := repository.NewMockProjectRepo()
	_ = projRepo.Create(&model.Project{ID: 501, UserID: 1, Name: "P1"})
	assetRepo := repository.NewMockAssetRepo([]model.Asset{{
		ID: 601, ProjectID: 501, Type: "video", FileName: "clip.mp4", StoragePath: mediaSrv.URL + "/clip.mp4",
	}})
	projectService := service.NewProjectService(projRepo)
	assetService := service.NewAssetService(assetRepo, projectService)
	uploadService := service.NewUploadService(assetRepo, projectService, nil, "", "").WithStreamAllowedHosts("127.0.0.1")
	h := NewAssetHandler(assetService, uploadService)

	r := gin.New()
	r.GET("/assets/:id/stream", func(c *gin.Context) {
		uid := c.Query("u")
		n, _ := strconv.Atoi(uid)
		c.Set("user_id", uint(n))
		c.Next()
	}, h.Stream)

	okReq := httptest.NewRequest(http.MethodGet, "/assets/601/stream?u=1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, okReq)
	if w.Code != 200 || w.Body.String() != "FAKEVIDEOBYTES" {
		t.Fatalf("owner stream failed: code=%d body=%s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "video/mp4" {
		t.Fatalf("expected video/mp4 content-type, got %s", ct)
	}

	forbidden := httptest.NewRecorder()
	r.ServeHTTP(forbidden, httptest.NewRequest(http.MethodGet, "/assets/601/stream?u=2", nil))
	if forbidden.Code != http.StatusNotFound {
		t.Fatalf("expected non-owner to get 404, got %d", forbidden.Code)
	}
}

func TestOutlineEmptyScenesAndEnglishHeuristic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// LLM 返回空 scenes 数组时应返回 502，而不是 panic
	h := NewAIHandler(&stubOutlineLLM{reply: `{"title":"empty","scenes":[]}`})
	r := gin.New()
	r.POST("/outline", h.Outline)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/outline", bytes.NewReader([]byte(`{"prompt":"test","language":"en-US"}`))))
	if w.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 for empty scenes, got %d body=%s", w.Code, w.Body.String())
	}

	// 英文请求在未配模型 Key 的启发式分支也应返回英文文案
	mh := NewAIHandler(ai.NewMockLLM())
	r2 := gin.New()
	r2.POST("/outline", mh.Outline)
	w2 := httptest.NewRecorder()
	r2.ServeHTTP(w2, httptest.NewRequest(http.MethodPost, "/outline", bytes.NewReader([]byte(`{"prompt":"Tokyo night walk","language":"en-US","ratio":"9:16","durationSec":24}`))))
	if w2.Code != 200 {
		t.Fatalf("expected 200, got %d", w2.Code)
	}
	var out outlineResp
	if err := json.Unmarshal(w2.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Source != "heuristic" || len(out.Scenes) != 4 || out.Scenes[0].Title != "Act 1 · Hook" {
		t.Fatalf("expected English heuristic acts, got %+v", out)
	}
}

func TestOutlineHandlerUsesPerUserBYOKLLM(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// 服务端全局是 Mock（无全局 Key），但用户 7 配了 BYOK：大纲应走用户自己的模型
	byok := &stubOutlineLLM{reply: "{\"title\":\"BYOK 大纲\",\"scenes\":[{\"title\":\"起\",\"summary\":\"s1\",\"visual\":\"v1\",\"durationSec\":10},{\"title\":\"承\",\"summary\":\"s2\",\"visual\":\"v2\",\"durationSec\":10},{\"title\":\"转\",\"summary\":\"s3\",\"visual\":\"v3\",\"durationSec\":10},{\"title\":\"合\",\"summary\":\"s4\",\"visual\":\"v4\",\"durationSec\":10}]}"}
	h := NewAIHandler(ai.NewMockLLM())
	h.SetLLMResolver(func(userID uint) ai.LLMClient {
		if userID == 7 {
			return byok
		}
		return nil
	})
	r := gin.New()
	r.POST("/outline", func(c *gin.Context) {
		uid, _ := strconv.Atoi(c.Query("u"))
		c.Set("user_id", uint(uid))
		c.Next()
	}, h.Outline)

	body := []byte(`{"prompt":"城市漫游","ratio":"16:9","durationSec":40}`)

	// 用户 7：走 BYOK 模型
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/outline?u=7", bytes.NewReader(body)))
	var out outlineResp
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Source != "llm" || out.Title != "BYOK 大纲" {
		t.Fatalf("expected BYOK llm outline, got %+v", out)
	}

	// 用户 8：没有 BYOK，回退全局 Mock → 启发式
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, httptest.NewRequest(http.MethodPost, "/outline?u=8", bytes.NewReader(body)))
	var hOut outlineResp
	if err := json.Unmarshal(w2.Body.Bytes(), &hOut); err != nil {
		t.Fatal(err)
	}
	if hOut.Source != "heuristic" || len(hOut.Scenes) != 4 {
		t.Fatalf("expected heuristic fallback for user without BYOK, got %+v", hOut)
	}
}
