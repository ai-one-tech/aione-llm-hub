package gateway

import (
	"context"
	"testing"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

func fp(v float64) *float64 { return &v }

// 费用按实际承接调用的模型计算：主模型失败降级到备用模型后，用备用模型单价并快照。
func TestCostUsesFallbackModelPrice(t *testing.T) {
	var calls []string
	rec := &recSink{}
	rt := runtimeWith(true, 0)
	rt.Primary.Model.Pricing = domain.Pricing{Input: 100, Output: 100}
	rt.Fallback.Model.Pricing = domain.Pricing{Input: 2, Output: 8}
	svc := newSvc(rt, &switchProvider{calls: &calls, failModel: "primary"}, rec)
	if err := svc.Execute(context.Background(), in(map[string]any{"text": "x"}, false), &fakeSink{}); err != nil {
		t.Fatal(err)
	}
	e := rec.evs[0]
	// usage: prompt 1 / completion 1 → (1×2 + 1×8) / 1e6
	if !e.FallbackUsed || e.Cost != 0.00001 || e.Price.Input != 2 || e.Price.Output != 8 {
		t.Fatalf("应按备用模型计费并快照单价: %+v cost=%v", e.Price, e.Cost)
	}
}

// 缓存 token 随 usage 进入事件，并按缓存价计费；缓存价为空回落输入价。
func TestCostWithCacheTokens(t *testing.T) {
	var calls []string
	rec := &recSink{}
	rt := runtimeWith(false, 0)
	rt.Primary.Model.Pricing = domain.Pricing{Input: 12, Output: 36, CacheHit: fp(1.5)}
	u := &port.Usage{PromptTokens: 1000, CompletionTokens: 500, TotalTokens: 1500, CachedTokens: 800}
	svc := newSvc(rt, fakeProvider{calls: &calls, usage: u, content: "ok"}, rec)
	if err := svc.Execute(context.Background(), in(map[string]any{"text": "x"}, false), &fakeSink{}); err != nil {
		t.Fatal(err)
	}
	e := rec.evs[0]
	if e.CachedTokens != 800 || e.Cost != 0.0216 || e.Price.CacheHit != 1.5 || e.Price.CacheWrite != 12 {
		t.Fatalf("缓存计费错误: cached=%d cost=%v price=%+v", e.CachedTokens, e.Cost, e.Price)
	}
}

// 失败调用 token 为 0，费用为 0；未定价模型费用为 0。
func TestCostZeroCases(t *testing.T) {
	var calls []string
	rec := &recSink{}
	rt := runtimeWith(false, 0)
	rt.Primary.Model.Pricing = domain.Pricing{Input: 2, Output: 8}
	svc := newSvc(rt, fakeProvider{calls: &calls, fail: true}, rec)
	_ = svc.Execute(context.Background(), in(map[string]any{"text": "x"}, false), &fakeSink{})
	if rec.evs[0].Cost != 0 {
		t.Fatalf("失败调用费用应为 0: %v", rec.evs[0].Cost)
	}
	rec2 := &recSink{}
	svc2 := newSvc(runtimeWith(false, 0), fakeProvider{calls: &calls, usage: &port.Usage{PromptTokens: 9, CompletionTokens: 9, TotalTokens: 18}, content: "ok"}, rec2)
	if err := svc2.Execute(context.Background(), in(map[string]any{"text": "x"}, false), &fakeSink{}); err != nil || rec2.evs[0].Cost != 0 {
		t.Fatalf("未定价费用应为 0: %v %v", err, rec2.evs[0].Cost)
	}
}
