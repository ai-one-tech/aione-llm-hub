package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/pkg/reqctx"
)

func TestWithAuditCtx_SetsSourceIPAndOperatorID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	c.Request.RemoteAddr = "10.1.2.3:5555"

	ctx := withAuditCtx(c.Request.Context(), c, "http", 42)
	if reqctx.Source(ctx) != "http" || reqctx.OperatorID(ctx) != 42 || reqctx.ClientIP(ctx) != "10.1.2.3" {
		t.Fatalf("source=%q id=%d ip=%q", reqctx.Source(ctx), reqctx.OperatorID(ctx), reqctx.ClientIP(ctx))
	}
}

func TestMCPRequest_SetsAuditContext(t *testing.T) {
	e := newMcpHTTP(t)
	_, raw := e.createToken(t)
	w := e.rpc(raw, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"whoami"}}`)
	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(body, `source\":\"mcp\"`) || !strings.Contains(body, `operatorId\":1`) {
		t.Fatalf("MCP 上下文应带 source=mcp 与操作人 ID: %d %s", w.Code, body)
	}
}
