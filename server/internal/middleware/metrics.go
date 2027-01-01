package middleware

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/weaveclip/server/internal/metrics"
)

// Metrics 记录每个请求的计数与耗时（route 取 gin 的 FullPath 模板，避免高基数；未匹配记为 unmatched）。
func Metrics() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		metrics.Default().ObserveHTTP(c.Request.Method, route, c.Writer.Status(), time.Since(start))
	}
}
