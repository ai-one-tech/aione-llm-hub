package http

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestSwitchableConcurrentSwap(t *testing.T) {
	sw := NewSwitchable()
	mk := func(body string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
	}
	rec := httptest.NewRecorder()
	sw.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 503 {
		t.Fatalf("未设置 handler 应返回 503: %d", rec.Code)
	}
	sw.Set(mk("old"))
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				w := httptest.NewRecorder()
				sw.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
				if b := w.Body.String(); b != "old" && b != "new" {
					t.Errorf("响应只能来自旧或新路由: %q", b)
					return
				}
			}
		}()
	}
	sw.Set(mk("new"))
	wg.Wait()
	w := httptest.NewRecorder()
	sw.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Body.String() != "new" {
		t.Fatal("切换后应为新路由")
	}
}
