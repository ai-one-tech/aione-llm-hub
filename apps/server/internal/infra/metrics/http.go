package metrics

import (
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"aione-llm-hub/server/internal/domain"
)

// HTTP 路由组名称。
const (
	GroupGateway = "gateway" // /v1/*
	GroupAdmin   = "admin"   // /api/admin/*
	GroupOther   = "other"
)

// maxRoutes 路由模板数量上限，超限归入 "other"。
const maxRoutes = 300

// GroupOf 按请求路径前缀归类路由组。
func GroupOf(path string) string {
	switch {
	case strings.HasPrefix(path, "/v1/"):
		return GroupGateway
	case strings.HasPrefix(path, "/api/admin/"):
		return GroupAdmin
	default:
		return GroupOther
	}
}

type httpBucket struct {
	reqs                   int64
	s2xx, s3xx, s4xx, s5xx int64
	bytes                  int64
	lat                    hist
}

type httpGroup struct {
	ring     minuteRing[httpBucket]
	inflight int64
	panics   int64
}

type httpRoute struct{ ring minuteRing[httpBucket] }

// HTTPCollector gin HTTP 层负载聚合器：按路由组与路由模板统计。
type HTTPCollector struct {
	now      func() time.Time
	inflight atomic.Int64
	mu       sync.Mutex
	groups   map[string]*httpGroup
	routes   map[string]*httpRoute
}

func NewHTTPCollector() *HTTPCollector {
	return &HTTPCollector{now: time.Now, groups: map[string]*httpGroup{}, routes: map[string]*httpRoute{}}
}

func (h *HTTPCollector) group(name string) *httpGroup {
	g := h.groups[name]
	if g == nil {
		g = &httpGroup{}
		h.groups[name] = g
	}
	return g
}

// Begin 记录一个请求开始，返回开始时间，供 End 计算耗时。
func (h *HTTPCollector) Begin(group string) time.Time {
	h.inflight.Add(1)
	h.mu.Lock()
	h.group(group).inflight++
	h.mu.Unlock()
	return h.now()
}

// End 记录请求结束。route 为路由模板（空表示未匹配）；panicked 时按 500 计并累加 panic 计数。
func (h *HTTPCollector) End(group, route string, start time.Time, status, bytes int, panicked bool) {
	h.finish(group, route, start, status, bytes, panicked)
}

func (h *HTTPCollector) finish(group, route string, start time.Time, status, bytes int, panicked bool) {
	defer func() { _ = recover() }()
	h.inflight.Add(-1)
	now := h.now()
	m := now.Unix() / 60
	dur := now.Sub(start).Milliseconds()
	h.mu.Lock()
	defer h.mu.Unlock()
	g := h.group(group)
	if g.inflight > 0 {
		g.inflight--
	}
	if panicked {
		g.panics++
		status = 500
	}
	record := func(b *httpBucket) {
		b.reqs++
		switch {
		case status >= 500:
			b.s5xx++
		case status >= 400:
			b.s4xx++
		case status >= 300:
			b.s3xx++
		default:
			b.s2xx++
		}
		if bytes > 0 {
			b.bytes += int64(bytes)
		}
		b.lat.add(dur)
	}
	record(g.ring.at(m))
	if route == "" {
		route = "unmatched"
	}
	r := h.routes[route]
	if r == nil {
		if len(h.routes) >= maxRoutes {
			route = "other"
			r = h.routes[route]
		}
		if r == nil {
			r = &httpRoute{}
			h.routes[route] = r
		}
	}
	record(r.ring.at(m))
}

func sumBuckets(r *minuteRing[httpBucket], m int64, n int) (agg httpBucket) {
	r.each(m, n, func(b *httpBucket) {
		agg.reqs += b.reqs
		agg.s2xx += b.s2xx
		agg.s3xx += b.s3xx
		agg.s4xx += b.s4xx
		agg.s5xx += b.s5xx
		agg.bytes += b.bytes
		agg.lat.merge(&b.lat)
	})
	return agg
}

// Snapshot 返回 HTTP 层负载快照（窗口 5 分钟；RPS 与吞吐按最近 60 秒滚动估算）。
func (h *HTTPCollector) Snapshot() domain.HTTPSnapshot {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	m := now.Unix() / 60
	secInto := float64(now.Unix() - m*60)
	out := domain.HTTPSnapshot{Inflight: h.inflight.Load()}
	for _, name := range []string{GroupGateway, GroupAdmin, GroupOther} {
		g := h.groups[name]
		st := domain.HTTPGroupStats{Name: name}
		if g != nil {
			a := sumBuckets(&g.ring, m, 5)
			recent := sumBuckets(&g.ring, m, 2) // 上一分钟 + 当前分钟
			st.Inflight, st.Panics = g.inflight, g.panics
			st.Requests5m, st.S2xx, st.S3xx, st.S4xx, st.S5xx = a.reqs, a.s2xx, a.s3xx, a.s4xx, a.s5xx
			st.Rate5xx = ratio(a.s5xx, a.reqs)
			st.P50MS, st.P95MS, st.P99MS = a.lat.quantile(0.5), a.lat.quantile(0.95), a.lat.quantile(0.99)
			st.RPS = float64(recent.reqs) / (60 + secInto)
			st.BytesPerSec = float64(recent.bytes) / (60 + secInto)
		}
		out.Groups = append(out.Groups, st)
	}
	for name, r := range h.routes {
		a := sumBuckets(&r.ring, m, 5)
		if a.reqs == 0 {
			continue
		}
		out.Routes = append(out.Routes, domain.HTTPRouteStats{Route: name, Requests: a.reqs, S5xx: a.s5xx, P95MS: a.lat.quantile(0.95)})
	}
	sort.Slice(out.Routes, func(i, j int) bool {
		if out.Routes[i].Requests != out.Routes[j].Requests {
			return out.Routes[i].Requests > out.Routes[j].Requests
		}
		return out.Routes[i].Route < out.Routes[j].Route
	})
	if len(out.Routes) > 10 {
		out.Routes = out.Routes[:10]
	}
	return out
}
