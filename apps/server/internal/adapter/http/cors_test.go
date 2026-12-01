package http

import (
	nethttp "net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

const testOrigin = "http://192.168.1.227:8082"

// corsEngine 复刻 router.go 的相关结构：全局 cors 中间件 + 只注册了 POST 的网关路由（没有任何 OPTIONS 路由）。
func corsEngine(allowed []string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(cors(allowed))
	r.POST("/v1/chat/completions", func(c *gin.Context) { c.String(200, "ok") })
	r.POST("/api/admin/login", func(c *gin.Context) { c.String(200, "ok") })
	return r
}

func send(r *gin.Engine, method, path, origin string, extra map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func preflight(r *gin.Engine, path, origin string) *httptest.ResponseRecorder {
	return send(r, nethttp.MethodOptions, path, origin, map[string]string{
		"Access-Control-Request-Method":  "POST",
		"Access-Control-Request-Headers": "authorization,content-type,x-stainless-os",
	})
}

func TestCORSPreflightAllowedOrigin(t *testing.T) {
	w := preflight(corsEngine([]string{testOrigin}), "/v1/chat/completions", testOrigin)
	if w.Code != nethttp.StatusNoContent {
		t.Fatalf("预检应返回 204，实际 %d", w.Code)
	}
	h := w.Header()
	if h.Get("Access-Control-Allow-Origin") != testOrigin {
		t.Fatalf("Allow-Origin = %q", h.Get("Access-Control-Allow-Origin"))
	}
	if h.Get("Access-Control-Allow-Headers") != "authorization,content-type,x-stainless-os" {
		t.Fatalf("Allow-Headers = %q", h.Get("Access-Control-Allow-Headers"))
	}
	if h.Get("Access-Control-Allow-Methods") == "" || h.Get("Access-Control-Max-Age") == "" {
		t.Fatal("缺少 Allow-Methods / Max-Age")
	}
	if h.Get("Access-Control-Allow-Credentials") != "" {
		t.Fatal("不得下发 Allow-Credentials")
	}
}

func TestCORSActualRequestCarriesHeaders(t *testing.T) {
	w := send(corsEngine([]string{testOrigin}), nethttp.MethodPost, "/v1/chat/completions", testOrigin, nil)
	if w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != testOrigin {
		t.Fatalf("code=%d origin=%q", w.Code, w.Header().Get("Access-Control-Allow-Origin"))
	}
	if w.Header().Get("Access-Control-Expose-Headers") != "X-Request-Id" || w.Header().Get("Vary") != "Origin" {
		t.Fatalf("expose=%q vary=%q", w.Header().Get("Access-Control-Expose-Headers"), w.Header().Get("Vary"))
	}
}

func TestCORSOriginMatchIsCaseInsensitiveButExact(t *testing.T) {
	r := corsEngine([]string{testOrigin})
	if w := send(r, nethttp.MethodPost, "/v1/chat/completions", "HTTP://192.168.1.227:8082", nil); w.Header().Get("Access-Control-Allow-Origin") == "" {
		t.Fatal("大小写不同的同一来源应放行")
	}
	for _, bad := range []string{"http://192.168.1.227:8083", "http://192.168.1.227:8082.evil.test", "https://192.168.1.227:8082", "null"} {
		w := send(r, nethttp.MethodPost, "/v1/chat/completions", bad, nil)
		if w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("不应放行来源 %q", bad)
		}
	}
}

func TestCORSDisallowedPreflightIsNotAnswered(t *testing.T) {
	w := preflight(corsEngine([]string{testOrigin}), "/v1/chat/completions", "http://evil.test")
	if w.Header().Get("Access-Control-Allow-Origin") != "" || w.Code == nethttp.StatusNoContent {
		t.Fatalf("不在名单内的预检不应被放行: code=%d", w.Code)
	}
}

func TestCORSOnlyForGatewayPaths(t *testing.T) {
	w := preflight(corsEngine([]string{testOrigin}), "/api/admin/login", testOrigin)
	if w.Header().Get("Access-Control-Allow-Origin") != "" || w.Code == nethttp.StatusNoContent {
		t.Fatalf("管理端不得开放跨域: code=%d", w.Code)
	}
}

func TestCORSDisabledWhenNoOrigins(t *testing.T) {
	w := preflight(corsEngine(nil), "/v1/chat/completions", testOrigin)
	if w.Header().Get("Access-Control-Allow-Origin") != "" || w.Code != nethttp.StatusNotFound {
		t.Fatalf("未配置时应与原行为一致(404): code=%d", w.Code)
	}
}

func TestCORSRequestWithoutOriginUntouched(t *testing.T) {
	w := send(corsEngine([]string{testOrigin}), nethttp.MethodPost, "/v1/chat/completions", "", nil)
	if w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != "" || w.Header().Get("Vary") != "" {
		t.Fatalf("非浏览器请求不应被改动: code=%d headers=%v", w.Code, w.Header())
	}
}

func TestCORSWildcardAllowsAnyOrigin(t *testing.T) {
	r := corsEngine([]string{"*"})
	w := preflight(r, "/v1/chat/completions", "http://anything.test")
	if w.Code != nethttp.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("code=%d origin=%q", w.Code, w.Header().Get("Access-Control-Allow-Origin"))
	}
	if w.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatal("不得下发 Allow-Credentials")
	}
	if w := preflight(r, "/api/admin/login", "http://anything.test"); w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("通配也不得开放管理端")
	}
}
