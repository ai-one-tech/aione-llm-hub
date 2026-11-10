package admin

import (
	"context"
	"fmt"
	"sync"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

const (
	nameCacheTTL  = 30 * time.Second
	todayCacheTTL = 5 * time.Second
)

type providerLister interface {
	List(ctx context.Context) ([]domain.Provider, error)
}

type modelLister interface {
	List(ctx context.Context, providerID *int64) ([]domain.Model, error)
}

type trendReader interface {
	Trend(ctx context.Context, from, to time.Time, sceneID *int64) ([]domain.UsagePoint, error)
}

// EntityView 供应商/模型的实时状态，附带显示名与异常标记。
type EntityView struct {
	domain.EntityStatus
	Name     string
	Desc     string // 模型所属供应商名称
	Abnormal bool
}

// RealtimeResult 实时监控快照。System 仅超级管理员可见（其余为 nil）。
type RealtimeResult struct {
	ServerTimeMS  int64
	UptimeSeconds int64
	TodayCalls    int64
	Workspace     domain.WorkspaceMetrics
	Providers     []EntityView
	Models        []EntityView
	System        *domain.SystemSnapshot
}

// RealtimeUsecase 实时监控查询：调用指标按当前工作空间隔离，系统负载与诊断仅超管可见。
type RealtimeUsecase struct {
	calls      port.MetricsReader
	system     port.SystemMetricsReader
	providers  providerLister
	models     modelLister
	usage      trendReader
	thresholds func() domain.MetricThresholds
	now        func() time.Time
	start      time.Time

	mu         sync.Mutex
	namesAt    time.Time
	provNames  map[int64]string
	modelNames map[int64]domain.Model
	today      map[int64]todayEntry
}

type todayEntry struct {
	at    time.Time
	calls int64
}

func NewRealtimeUsecase(calls port.MetricsReader, system port.SystemMetricsReader, providers providerLister,
	models modelLister, usage trendReader, thresholds func() domain.MetricThresholds) *RealtimeUsecase {
	now := time.Now
	return &RealtimeUsecase{calls: calls, system: system, providers: providers, models: models, usage: usage,
		thresholds: thresholds, now: now, start: now(), today: map[int64]todayEntry{}}
}

// Get 返回当前工作空间的实时快照；isSuper 为 true 时附带系统负载与诊断。
func (u *RealtimeUsecase) Get(ctx context.Context, isSuper bool) (*RealtimeResult, error) {
	ws, ok := reqctx.WorkspaceID(ctx)
	if !ok {
		return nil, apperr.BadRequest("缺少工作空间")
	}
	th := u.thresholds()
	m := u.calls.Workspace(ws)
	u.refreshNames(ctx)

	out := &RealtimeResult{
		ServerTimeMS: u.now().UnixMilli(), UptimeSeconds: int64(u.now().Sub(u.start).Seconds()),
		TodayCalls: u.todayCalls(ctx, ws), Workspace: m,
	}
	out.Providers = u.views(m.Providers, th, func(id int64) (string, string) { return u.providerName(id), "" })
	out.Models = u.views(m.Models, th, func(id int64) (string, string) {
		md, ok := u.modelName(id)
		if !ok {
			return fmt.Sprintf("模型 #%d", id), ""
		}
		return md.Name, u.providerName(md.ProviderID)
	})
	if isSuper && u.system != nil {
		s := u.system.System()
		out.System = &s
	}
	return out, nil
}

func (u *RealtimeUsecase) views(in []domain.EntityStatus, th domain.MetricThresholds, name func(int64) (string, string)) []EntityView {
	out := make([]EntityView, 0, len(in))
	for _, e := range in {
		n, desc := name(e.ID)
		abnormal := e.Calls5m >= int64(th.AbnormalMinCalls) && e.ErrorRate != nil && *e.ErrorRate*100 >= float64(th.AbnormalErrPct)
		out = append(out, EntityView{EntityStatus: e, Name: n, Desc: desc, Abnormal: abnormal})
	}
	return out
}

func (u *RealtimeUsecase) providerName(id int64) string {
	u.mu.Lock()
	defer u.mu.Unlock()
	if n, ok := u.provNames[id]; ok {
		return n
	}
	return fmt.Sprintf("供应商 #%d", id)
}

func (u *RealtimeUsecase) modelName(id int64) (domain.Model, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	m, ok := u.modelNames[id]
	return m, ok
}

// refreshNames 定期刷新供应商/模型显示名；失败时沿用旧缓存（回退为 ID 展示）。
func (u *RealtimeUsecase) refreshNames(ctx context.Context) {
	u.mu.Lock()
	fresh := u.now().Sub(u.namesAt) < nameCacheTTL
	u.mu.Unlock()
	if fresh {
		return
	}
	ps, perr := u.providers.List(ctx)
	ms, merr := u.models.List(ctx, nil)
	u.mu.Lock()
	defer u.mu.Unlock()
	u.namesAt = u.now()
	if perr == nil {
		u.provNames = make(map[int64]string, len(ps))
		for _, p := range ps {
			u.provNames[p.ID] = p.Name
		}
	}
	if merr == nil {
		u.modelNames = make(map[int64]domain.Model, len(ms))
		for _, m := range ms {
			u.modelNames[m.ID] = m
		}
	}
}

// todayCalls 今日累计调用数（来自已落库日志，按工作空间缓存 5 秒）；查询失败时返回 0。
func (u *RealtimeUsecase) todayCalls(ctx context.Context, ws int64) int64 {
	u.mu.Lock()
	if e, ok := u.today[ws]; ok && u.now().Sub(e.at) < todayCacheTTL {
		u.mu.Unlock()
		return e.calls
	}
	u.mu.Unlock()
	d := day(u.now())
	rows, err := u.usage.Trend(ctx, d, d, nil)
	var n int64
	if err == nil {
		for _, r := range rows {
			n += r.CallCount
		}
	}
	u.mu.Lock()
	u.today[ws] = todayEntry{at: u.now(), calls: n}
	u.mu.Unlock()
	return n
}
