package http

import (
	nethttp "net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// corsPathPrefix 只对调用入口开放跨域：/v1/* 用 API Key 鉴权，不依赖 Cookie。
// 管理端 /api/* 使用 Cookie 会话，开放跨域会让第三方网页借用登录态，因此不在此列。
const corsPathPrefix = "/v1/"

// cors 让浏览器端应用（如嵌入的 AI 助手）能直接调用网关。
//   - allowed 为空：不启用，行为与未引入该中间件时完全一致。
//   - allowed 含 "*"：允许任意来源，应答 Allow-Origin: *（不带凭据，与下方不下发 Allow-Credentials 一致）。
//   - 否则来源按精确匹配（allowed 已由配置层规范化为小写），不在名单内的请求不加任何 CORS 头，由浏览器拦截。
//   - 不下发 Allow-Credentials：网关不依赖 Cookie，避免任何带凭据的跨域读取。
//   - 预检（OPTIONS）直接在此应答。gin 的全局中间件对未匹配路由也会执行，故无需为每个路由注册 OPTIONS。
func cors(allowed []string) gin.HandlerFunc {
	if len(allowed) == 0 {
		return func(c *gin.Context) { c.Next() }
	}
	set := make(map[string]struct{}, len(allowed))
	for _, o := range allowed {
		set[o] = struct{}{}
	}
	_, any := set["*"]
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin == "" || !strings.HasPrefix(c.Request.URL.Path, corsPathPrefix) {
			c.Next()
			return
		}
		if _, ok := set[strings.ToLower(origin)]; !ok && !any {
			c.Next()
			return
		}
		h := c.Writer.Header()
		if any {
			h.Set("Access-Control-Allow-Origin", "*")
		} else {
			h.Add("Vary", "Origin")
			h.Set("Access-Control-Allow-Origin", origin)
		}
		h.Set("Access-Control-Expose-Headers", "X-Request-Id")
		if c.Request.Method == nethttp.MethodOptions && c.GetHeader("Access-Control-Request-Method") != "" {
			h.Add("Vary", "Access-Control-Request-Method")
			h.Add("Vary", "Access-Control-Request-Headers")
			h.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			// 回显请求声明的头：各家 SDK 会带不同的自定义头（x-stainless-*、anthropic-version 等）。
			if reqHeaders := c.GetHeader("Access-Control-Request-Headers"); reqHeaders != "" {
				h.Set("Access-Control-Allow-Headers", reqHeaders)
			}
			h.Set("Access-Control-Max-Age", "600")
			c.AbortWithStatus(nethttp.StatusNoContent)
			return
		}
		c.Next()
	}
}
