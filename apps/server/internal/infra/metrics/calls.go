package metrics

import (
	"sort"
	"sync"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

// maxSeries 指标序列数量上限；超限时先清理闲置序列，仍超限则并入 id=0 的“other”序列。
const maxSeries = 1000

type scopeKind uint8

const (
	kindWorkspace scopeKind = iota
	kindProvider
	kindModel
	kindGlobal
)

type seriesKey struct {
	kind scopeKind
	ws   int64
	id   int64
}

type callBucket struct {
	calls, fails, interrupted, fallback int64
	prompt, completion                  int64
	lat, ttfb                           hist
	concSec                             float64 // 并发 × 秒，用于求分钟内平均并发
}

type callSeries struct {
	ring       minuteRing[callBucket]
	inflight   int64
	last       time.Time // 并发积分的上次推进时间
	lastMinute int64     // 最近一次有调用结束的分钟，用于闲置清理
}

// advance 把当前并发按时间积分到各分钟桶。
func (s *callSeries) advance(now time.Time) {
	if s.last.IsZero() || now.Before(s.last) {
		s.last = now
		return
	}
	if now.Sub(s.last) > ringSize*time.Minute {
		s.last = now.Add(-ringSize * time.Minute)
	}
	if s.inflight <= 0 {
		s.last = now
		return
	}
	for s.last.Before(now) {
		end := s.last.Truncate(time.Minute).Add(time.Minute)
		if end.After(now) {
			end = now
		}
		s.ring.at(s.last.Unix() / 60).concSec += float64(s.inflight) * end.Sub(s.last).Seconds()
		s.last = end
	}
}

// Collector 网关调用的实时指标聚合器，实现 port.CallMetrics 与 port.MetricsReader。
type Collector struct {
	now    func() time.Time
	mu     sync.Mutex
	series map[seriesKey]*callSeries
}

func NewCollector() *Collector {
	return &Collector{now: time.Now, series: make(map[seriesKey]*callSeries)}
}

var (
	_ port.CallMetrics   = (*Collector)(nil)
	_ port.MetricsReader = (*Collector)(nil)
)

// get 返回序列，必要时创建。调用方需持有 c.mu。
func (c *Collector) get(k seriesKey, now time.Time) *callSeries {
	if s, ok := c.series[k]; ok {
		return s
	}
	if len(c.series) >= maxSeries {
		c.sweep(now)
		if len(c.series) >= maxSeries {
			k = seriesKey{kind: k.kind}
			if s, ok := c.series[k]; ok {
				return s
			}
		}
	}
	s := &callSeries{}
	c.series[k] = s
	return s
}

func (c *Collector) sweep(now time.Time) {
	m := now.Unix() / 60
	for k, s := range c.series {
		if s.inflight == 0 && m-s.lastMinute >= ringSize {
			delete(c.series, k)
		}
	}
}

// BeginCall 开始一次调用：计入工作空间与全局并发。
func (c *Collector) BeginCall(workspaceID int64) port.CallTracker {
	t := &tracker{c: c, ws: workspaceID}
	defer func() { _ = recover() }()
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	for _, k := range t.baseKeys() {
		s := c.get(k, now)
		s.advance(now)
		s.inflight++
	}
	return t
}

type tracker struct {
	c         *Collector
	ws        int64
	prov, mdl int64
	done      bool
}

func (t *tracker) baseKeys() []seriesKey {
	return []seriesKey{{kind: kindWorkspace, ws: t.ws}, {kind: kindGlobal}}
}

func (t *tracker) targetKeys() []seriesKey {
	var ks []seriesKey
	if t.prov != 0 {
		ks = append(ks, seriesKey{kind: kindProvider, ws: t.ws, id: t.prov})
	}
	if t.mdl != 0 {
		ks = append(ks, seriesKey{kind: kindModel, ws: t.ws, id: t.mdl})
	}
	return ks
}

func (t *tracker) SetTarget(providerID, modelID int64) {
	defer func() { _ = recover() }()
	t.c.mu.Lock()
	defer t.c.mu.Unlock()
	if t.done || (t.prov == providerID && t.mdl == modelID) {
		return
	}
	now := t.c.now()
	for _, k := range t.targetKeys() {
		s := t.c.get(k, now)
		s.advance(now)
		if s.inflight > 0 {
			s.inflight--
		}
	}
	t.prov, t.mdl = providerID, modelID
	for _, k := range t.targetKeys() {
		s := t.c.get(k, now)
		s.advance(now)
		s.inflight++
	}
}

func (t *tracker) Finish(ev *domain.CallEvent) {
	defer func() { _ = recover() }()
	t.c.mu.Lock()
	defer t.c.mu.Unlock()
	if t.done {
		return
	}
	t.done = true
	now := t.c.now()
	minute := now.Unix() / 60
	for _, k := range append(t.baseKeys(), t.targetKeys()...) {
		s := t.c.get(k, now)
		s.advance(now)
		if s.inflight > 0 {
			s.inflight--
		}
		s.lastMinute = minute
		if ev == nil {
			continue
		}
		b := s.ring.at(minute)
		b.calls++
		b.prompt += int64(ev.PromptTokens)
		b.completion += int64(ev.CompletionTokens)
		if ev.FallbackUsed {
			b.fallback++
		}
		switch ev.Status {
		case domain.CallFailed:
			b.fails++
		case domain.CallInterrupted:
			b.interrupted++
		case domain.CallSuccess:
			b.lat.add(ev.LatencyMS)
			if ev.Stream && ev.FirstByteMS > 0 {
				b.ttfb.add(ev.FirstByteMS)
			}
		}
	}
}

// window 汇总最近 n 个分钟桶（含当前未满分钟）。
func (s *callSeries) window(m int64, n int) domain.CallWindow {
	var w domain.CallWindow
	var lat, ttfb hist
	s.ring.each(m, n, func(b *callBucket) {
		w.Calls += b.calls
		w.Fails += b.fails
		w.Interrupted += b.interrupted
		w.Fallback += b.fallback
		w.PromptTokens += b.prompt
		w.CompletionTokens += b.completion
		lat.merge(&b.lat)
		ttfb.merge(&b.ttfb)
	})
	w.ErrorRate = ratio(w.Fails, w.Calls)
	w.FallbackRate = ratio(w.Fallback, w.Calls)
	w.P50MS, w.P95MS, w.P99MS = lat.quantile(0.50), lat.quantile(0.95), lat.quantile(0.99)
	w.TTFBP50MS, w.TTFBP95MS = ttfb.quantile(0.50), ttfb.quantile(0.95)
	return w
}

// Workspace 返回单个工作空间的实时指标快照；窗口按分钟桶近似，QPS 为最近 60 秒滚动估算。
func (c *Collector) Workspace(workspaceID int64) domain.WorkspaceMetrics {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	m := now.Unix() / 60
	secInto := float64(now.Unix() - m*60)

	out := domain.WorkspaceMetrics{Series: make([]domain.SeriesPoint, ringSize)}
	s := c.series[seriesKey{kind: kindWorkspace, ws: workspaceID}]
	for i := 0; i < ringSize; i++ {
		out.Series[i].TimeMS = (m - int64(ringSize-1-i)) * 60 * 1000
	}
	if s != nil {
		s.advance(now)
		out.Inflight = s.inflight
		out.W1, out.W5, out.W15 = s.window(m, 1), s.window(m, 5), s.window(m, 15)
		var recent int64
		for _, mm := range []int64{m - 1, m} {
			if b := s.ring.peek(mm); b != nil {
				recent += b.calls
			}
		}
		out.QPS = float64(recent) / (60 + secInto)
		for i := range out.Series {
			mm := m - int64(ringSize-1-i)
			b := s.ring.peek(mm)
			if b == nil {
				continue
			}
			secs := 60.0
			if mm == m {
				secs = secInto
				if secs < 1 {
					secs = 1
				}
			}
			out.Series[i] = domain.SeriesPoint{TimeMS: out.Series[i].TimeMS, Calls: b.calls, Fails: b.fails,
				PromptTokens: b.prompt, CompletionTokens: b.completion, AvgConcurrency: b.concSec / secs}
		}
	}
	out.Providers = c.entities(kindProvider, workspaceID, m, now)
	out.Models = c.entities(kindModel, workspaceID, m, now)
	return out
}

func (c *Collector) entities(kind scopeKind, ws, m int64, now time.Time) []domain.EntityStatus {
	var out []domain.EntityStatus
	for k, s := range c.series {
		if k.kind != kind || k.ws != ws {
			continue
		}
		s.advance(now)
		w := s.window(m, 5)
		if w.Calls == 0 && s.inflight == 0 {
			continue
		}
		out = append(out, domain.EntityStatus{ID: k.id, Inflight: s.inflight, Calls5m: w.Calls, ErrorRate: w.ErrorRate, P95MS: w.P95MS})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Calls5m != out[j].Calls5m {
			return out[i].Calls5m > out[j].Calls5m
		}
		if out[i].Inflight != out[j].Inflight {
			return out[i].Inflight > out[j].Inflight
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Global 返回跨工作空间的并发与近 5 分钟 P95。
func (c *Collector) Global() domain.GlobalCallStats {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.series[seriesKey{kind: kindGlobal}]
	if s == nil {
		return domain.GlobalCallStats{}
	}
	now := c.now()
	s.advance(now)
	return domain.GlobalCallStats{Inflight: s.inflight, P95MS: s.window(now.Unix()/60, 5).P95MS}
}
