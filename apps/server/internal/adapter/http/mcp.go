package http

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/adapter/mcp"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/admin"
)

// mcpHandler MCP 端点：Bearer 令牌鉴权，不接受会话 Cookie 与网关虚拟密钥。
type mcpHandler struct {
	srv          *mcp.Server
	auth         *admin.McpTokenUsecase
	maxBodyBytes func() int64
}

// post MCP JSON-RPC 入口（Streamable HTTP，无状态，JSON 应答）
//
//	@Summary	MCP 端点（JSON-RPC 2.0）
//	@Tags		mcp
//	@Accept		json
//	@Produce	json
//	@Param		Authorization	header	string	true	"Bearer mcp_xxx（MCP 管理令牌）"
//	@Success	200
//	@Success	202
//	@Router		/mcp [post]
func (h *mcpHandler) post(c *gin.Context) {
	p, err := h.auth.Authenticate(c.Request.Context(), bearerToken(c))
	if err != nil {
		fail(c, err)
		return
	}
	limit := int64(1 << 20)
	if h.maxBodyBytes != nil {
		limit = h.maxBodyBytes()
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, limit))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, ErrorResponse{Code: "too_large", Message: "请求体过大"})
			return
		}
		fail(c, apperr.BadRequest("读取请求体失败"))
		return
	}
	ctx := withAuditCtx(reqctx.WithWorkspace(reqctx.WithOperator(c.Request.Context(), p.User.Username), p.Token.WorkspaceID), c, "mcp", p.User.ID)
	resp := h.srv.Handle(ctx, p, body)
	if resp == nil {
		c.Status(http.StatusAccepted)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// notAllowed 不提供 SSE 流与会话终止。
func (h *mcpHandler) notAllowed(c *gin.Context) {
	c.Header("Allow", "POST")
	c.AbortWithStatusJSON(http.StatusMethodNotAllowed, ErrorResponse{Code: "method_not_allowed", Message: "仅支持 POST"})
}
