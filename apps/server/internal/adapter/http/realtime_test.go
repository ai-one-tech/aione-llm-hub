package http

import (
	"context"
	"encoding/json"
	nethttp "net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/metrics"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/pkg/session"
	"aione-llm-hub/server/internal/usecase/admin"
)

type rtNoProviders struct{}

func (rtNoProviders) List(context.Context) ([]domain.Provider, error) { return nil, nil }

type rtNoModels struct{}

func (rtNoModels) List(context.Context, *int64) ([]domain.Model, error) { return nil, nil }

type rtNoTrend struct{}

func (rtNoTrend) Trend(context.Context, time.Time, time.Time, *int64) ([]domain.UsagePoint, error) {
	return []domain.UsagePoint{{CallCount: 7}}, nil
}

type rtSystem struct{}

func (rtSystem) System() domain.SystemSnapshot {
	return domain.SystemSnapshot{SampledAtMS: 123, Alerts: []domain.Alert{{Rule: "cpu_high", Level: "warning"}}}
}

func realtimeEngine(isSuper bool, withSession bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	c := metrics.NewCollector()
	tr := c.BeginCall(5)
	tr.SetTarget(3, 9)
	uc := admin.NewRealtimeUsecase(c, rtSystem{}, rtNoProviders{}, rtNoModels{}, rtNoTrend{}, metrics.DefaultThresholds)
	r := gin.New()
	if withSession {
		ah := &authHandler{signer: session.NewSigner("0123456789abcdef"), ttl: func() time.Duration { return time.Hour }}
		r.Use(ah.requireSession())
	} else {
		r.Use(func(c *gin.Context) {
			c.Set(isSuperKey, isSuper)
			c.Request = c.Request.WithContext(reqctx.WithWorkspace(c.Request.Context(), 5))
		})
	}
	r.GET("/usage/realtime", (&realtimeHandler{uc: uc}).get)
	return r
}

func getRealtime(t *testing.T, r *gin.Engine) (int, map[string]any) {
	t.Helper()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(nethttp.MethodGet, "/usage/realtime", nil))
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return w.Code, body
}

func TestRealtimeUnauthenticated(t *testing.T) {
	if code, _ := getRealtime(t, realtimeEngine(false, true)); code != 401 {
		t.Fatalf("未登录应返回 401: %d", code)
	}
}

func TestRealtimeMemberHasNoSystem(t *testing.T) {
	code, body := getRealtime(t, realtimeEngine(false, false))
	if code != 200 {
		t.Fatalf("code=%d", code)
	}
	if _, ok := body["system"]; ok {
		t.Fatalf("非超管响应不应含 system: %v", body)
	}
	if body["inflight"].(float64) != 1 || body["todayCalls"].(float64) != 7 || len(body["series"].([]any)) != 60 {
		t.Fatalf("调用指标不符: %v", body)
	}
	if _, ok := body["w5"].(map[string]any)["errorRate"]; !ok {
		t.Fatal("无样本的比率应输出 null 而非省略")
	}
}

func TestRealtimeSuperHasSystem(t *testing.T) {
	code, body := getRealtime(t, realtimeEngine(true, false))
	if code != 200 {
		t.Fatalf("code=%d", code)
	}
	sys, ok := body["system"].(map[string]any)
	if !ok || sys["sampledAtMs"].(float64) != 123 || len(sys["alerts"].([]any)) != 1 {
		t.Fatalf("超管应含 system 与诊断: %v", body["system"])
	}
}
