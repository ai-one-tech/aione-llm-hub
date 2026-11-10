package admin

import (
	"context"
	"errors"
	"testing"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/reqctx"
)

type rtMetrics struct{ m domain.WorkspaceMetrics }

func (f rtMetrics) Workspace(int64) domain.WorkspaceMetrics { return f.m }
func (f rtMetrics) Global() domain.GlobalCallStats          { return domain.GlobalCallStats{} }

type rtSystem struct{}

func (rtSystem) System() domain.SystemSnapshot { return domain.SystemSnapshot{SampledAtMS: 1} }

type rtProviders struct {
	list []domain.Provider
	err  error
}

func (f rtProviders) List(context.Context) ([]domain.Provider, error) { return f.list, f.err }

type rtModels struct{ list []domain.Model }

func (f rtModels) List(context.Context, *int64) ([]domain.Model, error) { return f.list, nil }

type rtTrend struct {
	calls int
	n     int64
}

func (f *rtTrend) Trend(context.Context, time.Time, time.Time, *int64) ([]domain.UsagePoint, error) {
	f.calls++
	return []domain.UsagePoint{{CallCount: f.n}}, nil
}

func fp(v float64) *float64 { return &v }

func newRealtime(m domain.WorkspaceMetrics, trend *rtTrend, perr error) *RealtimeUsecase {
	return NewRealtimeUsecase(rtMetrics{m}, rtSystem{},
		rtProviders{list: []domain.Provider{{ID: 1, Name: "OpenAI"}}, err: perr},
		rtModels{list: []domain.Model{{ID: 10, Name: "gpt-x", ProviderID: 1}}},
		trend, func() domain.MetricThresholds {
			return domain.MetricThresholds{AbnormalMinCalls: 10, AbnormalErrPct: 20}
		})
}

func TestRealtimeAbnormalMarking(t *testing.T) {
	m := domain.WorkspaceMetrics{
		Providers: []domain.EntityStatus{{ID: 1, Calls5m: 50, ErrorRate: fp(0.4)}},
		Models: []domain.EntityStatus{
			{ID: 10, Calls5m: 3, ErrorRate: fp(1)},      // 样本不足
			{ID: 11, Calls5m: 10, ErrorRate: fp(0.2)},   // 恰好达到阈值
			{ID: 12, Calls5m: 100, ErrorRate: fp(0.05)}, // 正常
		},
	}
	u := newRealtime(m, &rtTrend{}, nil)
	r, err := u.Get(reqctx.WithWorkspace(context.Background(), 1), false)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Providers[0].Abnormal || r.Providers[0].Name != "OpenAI" {
		t.Fatalf("供应商应异常且有名称: %+v", r.Providers[0])
	}
	if r.Models[0].Abnormal || !r.Models[1].Abnormal || r.Models[2].Abnormal {
		t.Fatalf("异常判定错误: %+v", r.Models)
	}
	if r.Models[0].Name != "gpt-x" || r.Models[0].Desc != "OpenAI" {
		t.Fatalf("模型名称/所属供应商错误: %+v", r.Models[0])
	}
	if r.Models[1].Name != "模型 #11" {
		t.Fatalf("未知模型应回退为 ID: %q", r.Models[1].Name)
	}
}

func TestRealtimeNameFallbackOnError(t *testing.T) {
	m := domain.WorkspaceMetrics{Providers: []domain.EntityStatus{{ID: 1, Calls5m: 1}}}
	u := newRealtime(m, &rtTrend{}, errors.New("db down"))
	r, err := u.Get(reqctx.WithWorkspace(context.Background(), 1), false)
	if err != nil || r.Providers[0].Name != "供应商 #1" {
		t.Fatalf("名称查询失败应回退为 ID: %v %+v", err, r.Providers)
	}
}

func TestRealtimeSystemOnlyForSuper(t *testing.T) {
	u := newRealtime(domain.WorkspaceMetrics{}, &rtTrend{}, nil)
	ctx := reqctx.WithWorkspace(context.Background(), 1)
	if r, _ := u.Get(ctx, false); r.System != nil {
		t.Fatal("非超管不应包含 system")
	}
	if r, _ := u.Get(ctx, true); r.System == nil || r.System.SampledAtMS != 1 {
		t.Fatal("超管应包含 system")
	}
}

func TestRealtimeTodayCallsCached(t *testing.T) {
	trend := &rtTrend{n: 42}
	u := newRealtime(domain.WorkspaceMetrics{}, trend, nil)
	ctx := reqctx.WithWorkspace(context.Background(), 1)
	for i := 0; i < 3; i++ {
		r, _ := u.Get(ctx, false)
		if r.TodayCalls != 42 {
			t.Fatalf("今日调用数错误: %d", r.TodayCalls)
		}
	}
	if trend.calls != 1 {
		t.Fatalf("5 秒内应命中缓存，实际查询 %d 次", trend.calls)
	}
}

func TestRealtimeRequiresWorkspace(t *testing.T) {
	u := newRealtime(domain.WorkspaceMetrics{}, &rtTrend{}, nil)
	if _, err := u.Get(context.Background(), false); err == nil {
		t.Fatal("缺少工作空间应报错")
	}
}
