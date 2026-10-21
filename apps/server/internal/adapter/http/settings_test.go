package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/usecase/admin"
	"aione-llm-hub/server/internal/usecase/port"
)

type stubStore struct{ locked bool }

func (s *stubStore) List() []port.SettingValue {
	return []port.SettingValue{
		{SettingDef: port.SettingDef{Key: "LOG_LEVEL", Mode: port.SettingHot}, Value: "info", Running: "info", Locked: s.locked},
		{SettingDef: port.SettingDef{Key: "SESSION_SECRET", Mode: port.SettingRestart, Sensitive: true}, Value: "abcdefghijklmnop", Running: "abcdefghijklmnop"},
	}
}
func (s *stubStore) Validate(k, v string) error {
	if k == "LOG_LEVEL" && v == "trace" {
		return http.ErrNotSupported
	}
	return nil
}
func (s *stubStore) Save(map[string]string) error { return nil }

func doReq(h *settingsHandler, method, body string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/s", h.list)
	r.PUT("/s", h.update)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, "/s", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

func TestSettingsHandler(t *testing.T) {
	h := &settingsHandler{uc: admin.NewSettingsUsecase(&stubStore{})}
	w := doReq(h, "GET", "")
	if w.Code != 200 || strings.Contains(w.Body.String(), "abcdefghijklmnop") || !strings.Contains(w.Body.String(), "ab****op") {
		t.Fatalf("GET 应 200 且敏感项脱敏: %d %s", w.Code, w.Body)
	}
	if w := doReq(h, "PUT", `{"values":{"LOG_LEVEL":"trace"}}`); w.Code != 400 {
		t.Fatalf("校验失败应 400: %d", w.Code)
	}
	if w := doReq(h, "PUT", `{"values":{"LOG_LEVEL":"debug"}}`); w.Code != 200 {
		t.Fatalf("成功应 200: %d %s", w.Code, w.Body)
	}
	h = &settingsHandler{uc: admin.NewSettingsUsecase(&stubStore{locked: true})}
	if w := doReq(h, "PUT", `{"values":{"LOG_LEVEL":"debug"}}`); w.Code != 409 {
		t.Fatalf("锁定应 409: %d", w.Code)
	}
}
