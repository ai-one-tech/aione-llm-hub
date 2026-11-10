package metrics

import (
	"testing"
	"time"
)

func newTestHTTP() (*HTTPCollector, *clock) {
	ck := &clock{t: time.Date(2026, 11, 10, 10, 0, 30, 0, time.UTC)}
	h := NewHTTPCollector()
	h.now = ck.now
	return h, ck
}

func TestGroupOf(t *testing.T) {
	cases := map[string]string{"/v1/chat/completions": GroupGateway, "/api/admin/providers/1": GroupAdmin, "/healthz": GroupOther, "/v1": GroupOther}
	for p, want := range cases {
		if got := GroupOf(p); got != want {
			t.Errorf("GroupOf(%q)=%s want %s", p, got, want)
		}
	}
}

func TestHTTPGroupsAndInflight(t *testing.T) {
	h, ck := newTestHTTP()
	st := h.Begin(GroupGateway)
	if h.Snapshot().Inflight != 1 {
		t.Fatal("进行中请求应为 1")
	}
	ck.add(2 * time.Second)
	h.End(GroupGateway, "/v1/chat/completions", st, 200, 100, false)
	for i := 0; i < 29; i++ {
		s := h.Begin(GroupAdmin)
		h.End(GroupAdmin, "/api/admin/x", s, 200, 0, false)
	}
	snap := h.Snapshot()
	if snap.Inflight != 0 {
		t.Fatalf("结束后应归零: %d", snap.Inflight)
	}
	var gw, ad = snap.Groups[0], snap.Groups[1]
	if gw.Requests5m != 1 || ad.Requests5m != 29 {
		t.Fatalf("路由组应独立统计: gw=%+v ad=%+v", gw, ad)
	}
	if gw.RPS <= 0 || ad.RPS <= gw.RPS {
		t.Fatalf("RPS 错误: %v %v", gw.RPS, ad.RPS)
	}
}

func TestHTTPRouteTemplateAndStatus(t *testing.T) {
	h, _ := newTestHTTP()
	for _, code := range []int{200, 404, 500} {
		s := h.Begin(GroupAdmin)
		h.End(GroupAdmin, "/api/admin/providers/:id", s, code, 10, false)
	}
	s := h.Begin(GroupOther)
	h.End(GroupOther, "", s, 404, 0, false)
	snap := h.Snapshot()
	if len(snap.Routes) != 2 || snap.Routes[0].Route != "/api/admin/providers/:id" || snap.Routes[0].Requests != 3 || snap.Routes[0].S5xx != 1 {
		t.Fatalf("路由模板统计错误: %+v", snap.Routes)
	}
	if snap.Routes[1].Route != "unmatched" {
		t.Fatalf("未匹配路由应归 unmatched: %+v", snap.Routes)
	}
	ad := snap.Groups[1]
	if ad.S2xx != 1 || ad.S4xx != 1 || ad.S5xx != 1 || ad.Rate5xx == nil {
		t.Fatalf("状态码分类错误: %+v", ad)
	}
}

func TestHTTPPanicCountsAs5xx(t *testing.T) {
	h, _ := newTestHTTP()
	s := h.Begin(GroupGateway)
	h.End(GroupGateway, "/v1/x", s, 200, 0, true)
	gw := h.Snapshot().Groups[0]
	if gw.Panics != 1 || gw.S5xx != 1 || gw.S2xx != 0 {
		t.Fatalf("panic 应计 5xx 并累加: %+v", gw)
	}
}

func TestHTTPRouteCap(t *testing.T) {
	h, _ := newTestHTTP()
	for i := 0; i < maxRoutes+20; i++ {
		s := h.Begin(GroupOther)
		h.End(GroupOther, "/r/"+string(rune('a'+i%26))+string(rune('A'+i/26)), s, 200, 0, false)
	}
	if len(h.routes) > maxRoutes+1 {
		t.Fatalf("路由模板数应受限: %d", len(h.routes))
	}
}
