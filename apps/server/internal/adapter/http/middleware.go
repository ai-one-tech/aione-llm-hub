package http

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/pkg/secret"
)

const requestIDKey = "requestId"

// requestID 为每个请求生成 ID 并写入响应头 X-Request-Id。
func requestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id, _ := secret.RandomHex(8)
		c.Set(requestIDKey, id)
		c.Header("X-Request-Id", id)
		c.Next()
	}
}

// accessLog 记录请求访问日志；不记录任何 Authorization / Cookie 信息。
func accessLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		rid, _ := c.Get(requestIDKey)
		slog.Info("http",
			"rid", rid,
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"cost_ms", time.Since(start).Milliseconds(),
		)
	}
}
