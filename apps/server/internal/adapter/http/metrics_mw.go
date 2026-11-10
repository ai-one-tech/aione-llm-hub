package http

import (
	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/infra/metrics"
)

// httpMetrics 统计 HTTP 层负载（进行中请求数、路由组/路由模板维度的状态码、耗时、字节数）。
// 只读取 Writer 的状态与大小，不包装 ResponseWriter，因此不影响 SSE 流式写出。
// panic 时 defer 仍会运行并按 5xx 计入，随后 panic 继续向上由 Recovery 处理。
func httpMetrics(m *metrics.HTTPCollector) gin.HandlerFunc {
	return func(c *gin.Context) {
		if m == nil {
			c.Next()
			return
		}
		group := metrics.GroupOf(c.Request.URL.Path)
		start := m.Begin(group)
		panicked := true
		defer func() {
			m.End(group, c.FullPath(), start, c.Writer.Status(), c.Writer.Size(), panicked)
		}()
		c.Next()
		panicked = false
	}
}
