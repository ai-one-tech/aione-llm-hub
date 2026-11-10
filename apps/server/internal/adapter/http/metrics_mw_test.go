package http

import (
	nethttp "net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/infra/metrics"
)

func metricsEngine(m *metrics.HTTPCollector) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(gin.Recovery(), httpMetrics(m))
	r.GET("/api/admin/providers/:id", func(c *gin.Context) { c.String(200, "ok") })
	r.GET("/v1/boom", func(c *gin.Context) { panic("boom") })
	r.GET("/v1/stream", func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		c.Writer.WriteString("data: 1\n\n")
		c.Writer.Flush()
		c.Writer.WriteString("data: 2\n\n")
	})
	return r
}

func TestHTTPMetricsRouteTemplate(t *testing.T) {
	m := metrics.NewHTTPCollector()
	r := metricsEngine(m)
	for _, id := range []string{"12", "13"} {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(nethttp.MethodGet, "/api/admin/providers/"+id, nil))
	}
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(nethttp.MethodGet, "/nope", nil))
	snap := m.Snapshot()
	var tmpl, unmatched int64
	for _, rt := range snap.Routes {
		switch rt.Route {
		case "/api/admin/providers/:id":
			tmpl = rt.Requests
		case "unmatched":
			unmatched = rt.Requests
		}
	}
	if tmpl != 2 || unmatched != 1 || len(snap.Routes) != 2 {
		t.Fatalf("应按路由模板归并: %+v", snap.Routes)
	}
	if snap.Inflight != 0 {
		t.Fatalf("进行中请求应归零: %d", snap.Inflight)
	}
}

func TestHTTPMetricsPanicRecovered(t *testing.T) {
	m := metrics.NewHTTPCollector()
	w := httptest.NewRecorder()
	metricsEngine(m).ServeHTTP(w, httptest.NewRequest(nethttp.MethodGet, "/v1/boom", nil))
	if w.Code != 500 {
		t.Fatalf("panic 应被 Recovery 转为 500: %d", w.Code)
	}
	gw := m.Snapshot().Groups[0]
	if gw.Panics != 1 || gw.S5xx != 1 {
		t.Fatalf("应累计 panic 并计 5xx: %+v", gw)
	}
	if m.Snapshot().Inflight != 0 {
		t.Fatal("panic 后进行中请求应归零")
	}
}

func TestHTTPMetricsStreamingUntouched(t *testing.T) {
	m := metrics.NewHTTPCollector()
	w := httptest.NewRecorder()
	metricsEngine(m).ServeHTTP(w, httptest.NewRequest(nethttp.MethodGet, "/v1/stream", nil))
	if w.Body.String() != "data: 1\n\ndata: 2\n\n" || !w.Flushed {
		t.Fatalf("流式写出应不受影响: %q flushed=%v", w.Body.String(), w.Flushed)
	}
	if gw := m.Snapshot().Groups[0]; gw.Requests5m != 1 {
		t.Fatalf("流式请求应被统计: %+v", gw)
	}
}

func BenchmarkGinWithoutMetrics(b *testing.B) { benchEngine(b, nil) }
func BenchmarkGinWithMetrics(b *testing.B)    { benchEngine(b, metrics.NewHTTPCollector()) }

func benchEngine(b *testing.B, m *metrics.HTTPCollector) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(httpMetrics(m))
	r.GET("/v1/ping", func(c *gin.Context) { c.String(200, "ok") })
	req := httptest.NewRequest(nethttp.MethodGet, "/v1/ping", nil)
	w := &discardWriter{h: nethttp.Header{}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.ServeHTTP(w, req)
	}
}

type discardWriter struct{ h nethttp.Header }

func (d *discardWriter) Header() nethttp.Header      { return d.h }
func (d *discardWriter) Write(p []byte) (int, error) { return len(p), nil }
func (d *discardWriter) WriteHeader(int)             {}
