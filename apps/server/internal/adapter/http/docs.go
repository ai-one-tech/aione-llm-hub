package http

import (
	_ "embed"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

//go:embed docs/usage.md
var usageDoc string

// requestBaseURL 还原调用方看到的站点地址（兼容反向代理的 X-Forwarded-* 头）。
func requestBaseURL(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if v := c.GetHeader("X-Forwarded-Proto"); v != "" {
		scheme = strings.TrimSpace(strings.Split(v, ",")[0])
	}
	host := c.Request.Host
	if v := c.GetHeader("X-Forwarded-Host"); v != "" {
		host = strings.TrimSpace(strings.Split(v, ",")[0])
	}
	return scheme + "://" + host
}

// usageDocMarkdown 使用说明（Markdown）：无需登录，供人和 AI Agent 直接读取。
//
//	@Summary	使用说明（Markdown）
//	@Tags		system
//	@Produce	plain
//	@Success	200	{string}	string
//	@Router		/docs/usage.md [get]
func usageDocMarkdown(c *gin.Context) {
	body := strings.ReplaceAll(usageDoc, "{{BASE_URL}}", requestBaseURL(c))
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/markdown; charset=utf-8", []byte(body))
}
