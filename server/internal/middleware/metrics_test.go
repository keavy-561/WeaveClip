package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/weaveclip/server/internal/metrics"
)

func TestMetricsMiddlewareRecordsRouteTemplate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Metrics())
	r.GET("/api/metrics-probe/:id", func(c *gin.Context) { c.Status(http.StatusCreated) })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/metrics-probe/42", nil))
	if w.Code != http.StatusCreated {
		t.Fatalf("status=%d", w.Code)
	}
	out := metrics.Default().Render(nil)
	want := `weaveclip_http_requests_total{method="GET",route="/api/metrics-probe/:id",status="201"}`
	if !strings.Contains(out, want) {
		t.Fatalf("metrics output missing %q:\n%s", want, out)
	}
	// 未匹配路由（NoRoute）记为 unmatched
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/no-such-route", nil))
	if !strings.Contains(metrics.Default().Render(nil), `weaveclip_http_requests_total{method="POST",route="unmatched",status="404"}`) {
		t.Fatal("unmatched route should be recorded as unmatched")
	}
}
