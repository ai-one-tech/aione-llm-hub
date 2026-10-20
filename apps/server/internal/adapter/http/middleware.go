package http

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

// accessLog 记录请求访问日志；不记录任何 Authorization 信息。
func accessLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		slog.Info("http",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"cost_ms", time.Since(start).Milliseconds(),
		)
	}
}
