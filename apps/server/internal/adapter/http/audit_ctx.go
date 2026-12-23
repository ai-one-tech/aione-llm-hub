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
