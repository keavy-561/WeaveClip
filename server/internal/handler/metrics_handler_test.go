package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/weaveclip/server/internal/metrics"
	"github.com/weaveclip/server/internal/queue"
)

func TestMetricsHandler_TokenAuthAndQueueGauges(t *testing.T) {
	gin.SetMode(gin.TestMode)
	reg := metrics.NewRegistry()
	reg.ObserveHTTP("GET", "/api/health", 200, 5*time.Millisecond)
	q := queue.New("")
	h := NewMetricsHandler(reg, "s3cret", q)
	r := gin.New()
	r.GET("/api/metrics", h.Metrics)

	// 未带 token → 401
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/metrics", nil))
	if w.Code != 401 {
		t.Fatalf("missing token expected 401, got %d", w.Code)
	}
	// 错误 token → 401
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/metrics", nil)
	req.Header.Set("Authorization", "Bearer wrong")
	r.ServeHTTP(w, req)
	if w.Code != 401 {
		t.Fatalf("wrong token expected 401, got %d", w.Code)
	}
	// Bearer 正确 → 200 + Prometheus 文本 + 队列 gauge
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/metrics", nil)
	req.Header.Set("Authorization", "Bearer s3cret")
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("valid token expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("unexpected content-type %q", ct)
	}
	body := w.Body.String()
	for _, want := range []string{
		`weaveclip_http_requests_total{method="GET",route="/api/health",status="200"} 1`,
		`weaveclip_queue_pending{type="analyze:project"} 0`,
		`weaveclip_queue_active{type="render:render"} 0`,
		`weaveclip_queue_scheduled{type="render:render"} 0`,
		`weaveclip_queue_retry{type="render:render"} 0`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics body missing %q:\n%s", want, body)
		}
	}
	// ?token= 查询参数同样可用
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/metrics?token=s3cret", nil))
	if w.Code != 200 {
		t.Fatalf("query token expected 200, got %d", w.Code)
	}
}

func TestMetricsHandler_NoTokenIsPublic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewMetricsHandler(metrics.NewRegistry(), "", nil)
	r := gin.New()
	r.GET("/api/metrics", h.Metrics)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/metrics", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "weaveclip_goroutines") {
		t.Fatalf("public metrics expected 200 with gauges, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestMetricsHandler_QueueEnqueueAndProcessedCounters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	q := queue.New("")
	done := make(chan struct{}, 1)
	q.Register(queue.TypeAnalyze, func(ctx context.Context, payload []byte) error {
		done <- struct{}{}
		return errors.New("boom")
	})
	if _, err := q.Enqueue(context.Background(), queue.TypeAnalyze, map[string]int{"projectId": 1}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("inline handler not executed")
	}
	r := gin.New()
	h := NewMetricsHandler(metrics.Default(), "", q)
	r.GET("/api/metrics", h.Metrics)
	// 等待处理完成的 goroutine 记录指标
	deadline := time.Now().Add(2 * time.Second)
	for {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/metrics", nil))
		body := w.Body.String()
		if strings.Contains(body, `weaveclip_queue_enqueued_total{type="analyze:project"}`) &&
			strings.Contains(body, `weaveclip_queue_processed_total{result="failed",type="analyze:project"}`) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("queue counters not exposed:\n%s", body)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
