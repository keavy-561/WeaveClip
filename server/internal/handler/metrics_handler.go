package handler

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/weaveclip/server/internal/metrics"
	"github.com/weaveclip/server/internal/queue"
)

// MetricsHandler 暴露 Prometheus 文本指标（/api/metrics）。配置 METRICS_TOKEN 时需 Bearer 或 ?token= 校验。
type MetricsHandler struct {
	registry *metrics.Registry
	token    string
	queue    *queue.Queue
}

// NewMetricsHandler 创建指标处理器；q 为空时跳过队列深度采集。
func NewMetricsHandler(registry *metrics.Registry, token string, q *queue.Queue) *MetricsHandler {
	return &MetricsHandler{registry: registry, token: strings.TrimSpace(token), queue: q}
}

// Metrics GET /api/metrics
func (h *MetricsHandler) Metrics(c *gin.Context) {
	if h.token != "" {
		var tok string
		if auth := c.GetHeader("Authorization"); strings.HasPrefix(auth, "Bearer ") {
			tok = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		}
		if tok == "" {
			tok = strings.TrimSpace(c.Query("token"))
		}
		if subtle.ConstantTimeCompare([]byte(tok), []byte(h.token)) != 1 {
			Unauthorized(c, "invalid metrics token")
			return
		}
	}
	var gauges []metrics.Gauge
	if h.queue != nil {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		stats, err := h.queue.Stats(ctx)
		cancel()
		if err == nil {
			for _, s := range stats {
				labels := map[string]string{"type": s.Type}
				gauges = append(gauges,
					metrics.Gauge{Name: "weaveclip_queue_pending", Help: "Tasks waiting in queue.", Labels: labels, Value: float64(s.Pending)},
					metrics.Gauge{Name: "weaveclip_queue_active", Help: "Tasks currently being processed.", Labels: labels, Value: float64(s.Active)},
					metrics.Gauge{Name: "weaveclip_queue_scheduled", Help: "Tasks scheduled for future retry.", Labels: labels, Value: float64(s.Scheduled)},
					metrics.Gauge{Name: "weaveclip_queue_retry", Help: "Tasks waiting for retry.", Labels: labels, Value: float64(s.Retry)},
				)
			}
		}
	}
	c.Header("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	c.String(http.StatusOK, h.registry.Render(gauges))
}
