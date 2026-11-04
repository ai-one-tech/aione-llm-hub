package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"aione-llm-hub/server/internal/usecase/port"
	"aione-llm-hub/server/internal/usecase/setup"
)

type probeCounter struct {
	n atomic.Int32
}

func (p *probeCounter) Probe(context.Context, string) port.DBProbeResult {
	p.n.Add(1)
	return port.DBProbeResult{Connected: true, ServerVersionNum: 160000, CanCreate: true}
}
func (p *probeCounter) ConfigWritable() error          { return nil }
func (p *probeCounter) CurrentSessionSecret() string   { return "" }
func (p *probeCounter) CurrentEmail() setup.EmailInput { return setup.EmailInput{} }
func (p *probeCounter) Migrate(string, func(int, int)) error {
	return nil
}
func (p *probeCounter) Connect(context.Context, string) (setup.Session, error) {
	return nil, context.Canceled
}
func (p *probeCounter) Persist(string, string, map[string]string) error { return nil }

const testBody = `{"dbType":"remote","host":"db","port":5432,"user":"u","password":"pw","database":"d"}`

func post(h http.Handler, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func newSetup(token string, be *probeCounter) http.Handler {
	return NewSetupRouter(SetupDeps{Env: "local-dev", Setup: setup.New(be, "", token != ""), Token: token})
}

func TestSetupTokenEnforced(t *testing.T) {
	be := &probeCounter{}
	h := newSetup("tok-123", be)
	if w := post(h, "/api/setup/test-database", testBody, nil); w.Code != 403 {
		t.Fatalf("缺少令牌应 403: %d", w.Code)
	}
	if w := post(h, "/api/setup/test-database", testBody, map[string]string{setupTokenHeader: "wrong"}); w.Code != 403 {
		t.Fatalf("错误令牌应 403: %d", w.Code)
	}
	if w := post(h, "/api/setup/initialize", `{}`, map[string]string{setupTokenHeader: "wrong"}); w.Code != 403 {
		t.Fatalf("初始化缺令牌应 403: %d", w.Code)
	}
	if be.n.Load() != 0 {
		t.Fatal("令牌错误时不得发起任何数据库连接")
	}
	if w := post(h, "/api/setup/test-database", testBody, map[string]string{setupTokenHeader: "tok-123"}); w.Code != 200 {
		t.Fatalf("正确令牌应 200: %d %s", w.Code, w.Body)
	}
	if be.n.Load() != 1 {
		t.Fatal("正确令牌应执行一次检测")
	}
}

func TestSetupNoTokenWhenNotConfigured(t *testing.T) {
	be := &probeCounter{}
	if w := post(newSetup("", be), "/api/setup/test-database", testBody, nil); w.Code != 200 {
		t.Fatalf("未配置令牌应放行: %d", w.Code)
	}
}

func TestSetupRateLimit(t *testing.T) {
	be := &probeCounter{}
	h := newSetup("", be)
	for i := 0; i < 10; i++ {
		if w := post(h, "/api/setup/test-database", testBody, nil); w.Code != 200 {
			t.Fatalf("第 %d 次应通过: %d", i+1, w.Code)
		}
	}
	w := post(h, "/api/setup/test-database", testBody, nil)
	if w.Code != 429 {
		t.Fatalf("第 11 次应被限流: %d", w.Code)
	}
	if be.n.Load() != 10 {
		t.Fatalf("被限流的请求不得发起数据库连接: %d", be.n.Load())
	}
}

func TestIPLimiterWindowExpires(t *testing.T) {
	l := newIPLimiter(2, time.Minute)
	now := time.Now()
	l.now = func() time.Time { return now }
	if !l.allow("a") || !l.allow("a") || l.allow("a") {
		t.Fatal("窗口内第 3 次应被拒绝")
	}
	if !l.allow("b") {
		t.Fatal("不同来源互不影响")
	}
	now = now.Add(2 * time.Minute)
	if !l.allow("a") {
		t.Fatal("窗口过期后应放行")
	}
}

func TestSetupModeReturns503ForBusinessAPIs(t *testing.T) {
	h := newSetup("", &probeCounter{})
	for _, p := range []string{"/api/admin/auth/me", "/api/admin/providers", "/v1/models", "/v1/chat/completions"} {
		for _, m := range []string{http.MethodGet, http.MethodPost} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(m, p, nil))
			var body ErrorResponse
			_ = json.Unmarshal(w.Body.Bytes(), &body)
			if w.Code != 503 || body.Code != SetupRequiredCode {
				t.Fatalf("%s %s 应为 503 SETUP_REQUIRED: %d %s", m, p, w.Code, w.Body)
			}
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if w.Code != 200 {
		t.Fatalf("存活检查应 200: %d", w.Code)
	}
}

func TestSetupStatusHasNoSecrets(t *testing.T) {
	h := NewSetupRouter(SetupDeps{Env: "local-dev", Token: "tok-secret-xyz",
		Setup: setup.New(&probeCounter{}, "postgres://app:localpw@pg:5432/hub", true)})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/setup/status", nil))
	body := w.Body.String()
	if w.Code != 200 || strings.Contains(body, "localpw") || strings.Contains(body, "postgres://") || strings.Contains(body, "tok-secret-xyz") {
		t.Fatalf("状态响应不得含敏感信息: %d %s", w.Code, body)
	}
	var s SetupStatusResponse
	_ = json.Unmarshal(w.Body.Bytes(), &s)
	if s.Initialized || !s.LocalDatabaseAvailable || !s.TokenRequired {
		t.Fatalf("状态字段不符: %+v", s)
	}
}

func TestNormalModeHasNoSetupWriteRoutes(t *testing.T) {
	h := NewRouter(Deps{Env: "local-dev", SessionSecret: "s", SessionTTL: func() time.Duration { return time.Hour }})
	for _, p := range []string{"/api/setup/test-database", "/api/setup/initialize"} {
		if w := post(h, p, testBody, nil); w.Code != 404 {
			t.Fatalf("正常模式 %s 应 404: %d", p, w.Code)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/setup/status", nil))
	var s SetupStatusResponse
	_ = json.Unmarshal(w.Body.Bytes(), &s)
	if w.Code != 200 || !s.Initialized {
		t.Fatalf("正常模式状态应为已初始化: %d %s", w.Code, w.Body)
	}
}
