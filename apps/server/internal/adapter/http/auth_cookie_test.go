package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func cookieHeader(secure bool) string {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	(&authHandler{secure: secure}).setCookie(c, "v", 60)
	return w.Header().Get("Set-Cookie")
}

func TestSessionCookieSecureFlag(t *testing.T) {
	if got := cookieHeader(true); !strings.Contains(got, "Secure") {
		t.Fatalf("开启时应带 Secure: %s", got)
	}
	if got := cookieHeader(false); strings.Contains(got, "Secure") {
		t.Fatalf("关闭时不应带 Secure: %s", got)
	}
}
