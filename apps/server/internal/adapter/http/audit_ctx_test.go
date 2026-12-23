package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/usecase/admin"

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

type recAudit struct{ entries []audit.Entry }

func (r *recAudit) Record(_ context.Context, e audit.Entry) error {
	r.entries = append(r.entries, e)
	return nil
}

func TestLogout_RecordsAudit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := &recAudit{}
	h := &authHandler{uc: admin.NewAuthUsecase(nil).WithAudit(rec)}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/admin/auth/logout", nil)
	c.Set(usernameKey, "alice")
	h.logout(c)
	if len(rec.entries) != 1 || rec.entries[0].Action != audit.ActionLogout || rec.entries[0].TargetName != "alice" {
		t.Fatalf("登出应记录审计: %+v", rec.entries)
	}
}

func TestAuditContextMiddleware_SetsSourceAndIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var gotSource, gotIP string
	r := gin.New()
	r.Use(auditContext())
	r.GET("/x", func(c *gin.Context) {
		gotSource, gotIP = reqctx.Source(c.Request.Context()), reqctx.ClientIP(c.Request.Context())
	})
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.RemoteAddr = "10.9.8.7:1234"
	r.ServeHTTP(httptest.NewRecorder(), req)
	if gotSource != "http" || gotIP != "10.9.8.7" {
		t.Fatalf("source=%q ip=%q", gotSource, gotIP)
	}
}
