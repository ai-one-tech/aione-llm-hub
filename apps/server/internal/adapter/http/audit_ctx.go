package http

import (
	"context"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/pkg/reqctx"
)

// withAuditCtx 把审计所需的来源、客户端 IP、操作人 ID 写入 context。
func withAuditCtx(ctx context.Context, c *gin.Context, source string, operatorID int64) context.Context {
	ctx = reqctx.WithSource(ctx, source)
	ctx = reqctx.WithClientIP(ctx, c.ClientIP())
	if operatorID != 0 {
		ctx = reqctx.WithOperatorID(ctx, operatorID)
	}
	return ctx
}

// auditContext 为所有请求预置来源 http 与客户端 IP，使未登录的接口（登录、注册、邀请）也能被审计；
// 会话鉴权与 MCP 入口会在其基础上补全操作人，MCP 另将来源改为 mcp。
func auditContext() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request = c.Request.WithContext(withAuditCtx(c.Request.Context(), c, "http", 0))
		c.Next()
	}
}
