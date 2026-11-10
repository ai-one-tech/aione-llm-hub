package metrics

import (
	"testing"
	"time"

	"aione-llm-hub/server/internal/domain"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }
func newTestCollector() (*Collector, *clock) {
	ck := &clock{t: time.Date(2026, 11, 10, 10, 0, 30, 0, time.UTC)}
	c := NewCollector()
	c.now = ck.now
	return c, ck
}

func ev(status string, latency int64) *domain.CallEvent {
	return &domain.CallEvent{Status: status, LatencyMS: latency, PromptTokens: 10, CompletionTokens: 5}
}

func TestInflightLifecycle(t *testing.T) {
	c, _ := newTestCollector()
	a, b, d := c.BeginCall(1), c.BeginCall(1), c.BeginCall(1)
	if got := c.Workspace(1).Inflight; got != 3 {
		t.Fatalf("并发应为 3，得到 %d", got)
	}
	a.Finish(ev(domain.CallSuccess, 100))
	if got := c.Workspace(1).Inflight; got != 2 {
		t.Fatalf("并发应为 2，得到 %d", got)
	}
	a.Finish(ev(domain.CallSuccess, 100)) // 幂等
	b.Finish(ev(domain.CallFailed, 100))
	d.Finish(nil)
	if got := c.Workspace(1).Inflight; got != 0 {
		t.Fatalf("并发应归零，得到 %d", got)
	}
	if got := c.Global().Inflight; got != 0 {
		t.Fatalf("全局并发应归零，得到 %d", got)
	}
}

func TestWindowErrorRateAndInterrupted(t *testing.T) {
	c, _ := newTestCollector()
	for i := 0; i < 185; i++ {
		c.BeginCall(1).Finish(ev(domain.CallSuccess, int64(100+i)))
	}
	for i := 0; i < 10; i++ {
		c.BeginCall(1).Finish(ev(domain.CallFailed, 50))
	}
	for i := 0; i < 5; i++ {
		c.BeginCall(1).Finish(ev(domain.CallInterrupted, 50))
	}
	w := c.Workspace(1).W5
	if w.Calls != 200 || w.Fails != 10 || w.Interrupted != 5 {
		t.Fatalf("窗口统计错误: %+v", w)
	}
	if w.ErrorRate == nil || *w.ErrorRate != 0.05 {
		t.Fatalf("错误率应为 5%%（中断不计入）: %v", w.ErrorRate)
	}
	if w.PromptTokens != 2000 || w.CompletionTokens != 1000 {
		t.Fatalf("token 统计错误: %+v", w)
	}
}

func TestEmptyWindowReturnsNil(t *testing.T) {
	c, _ := newTestCollector()
	m := c.Workspace(7)
	if m.W5.ErrorRate != nil || m.W5.P95MS != nil || m.W5.Calls != 0 {
		t.Fatalf("无调用应返回空值: %+v", m.W5)
	}
	if len(m.Series) != 60 {
		t.Fatalf("序列长度应恒为 60，得到 %d", len(m.Series))
	}
}

func TestQuantilesOrderedAndBounded(t *testing.T) {
	c, _ := newTestCollector()
	for _, ms := range []int64{30, 80, 120, 450, 900, 1500, 3000} {
		c.BeginCall(1).Finish(ev(domain.CallSuccess, ms))
	}
	w := c.Workspace(1).W5
	p50, p95, p99 := *w.P50MS, *w.P95MS, *w.P99MS
	if !(p50 <= p95 && p95 <= p99) || p50 < 30 || p99 > 3000 {
		t.Fatalf("分位数异常: %d %d %d", p50, p95, p99)
	}
}

func TestSeriesZeroFillAndRoll(t *testing.T) {
	c, ck := newTestCollector()
	c.BeginCall(1).Finish(ev(domain.CallSuccess, 10))
	ck.add(10 * time.Minute)
	c.BeginCall(1).Finish(ev(domain.CallFailed, 10))
	s := c.Workspace(1).Series
	if len(s) != 60 || s[59].Calls != 1 || s[59].Fails != 1 || s[49].Calls != 1 {
		t.Fatalf("序列错误: last=%+v idx49=%+v", s[59], s[49])
	}
	ck.add(61 * time.Minute)
	if w := c.Workspace(1).W15; w.Calls != 0 {
		t.Fatalf("过期桶应被忽略: %+v", w)
	}
}

func TestWorkspaceIsolation(t *testing.T) {
	c, _ := newTestCollector()
	c.BeginCall(1).Finish(ev(domain.CallSuccess, 10))
	t2 := c.BeginCall(2)
	t2.SetTarget(9, 99)
	if m := c.Workspace(1); m.W5.Calls != 1 || m.Inflight != 0 || len(m.Models) != 0 {
		t.Fatalf("工作空间 1 不应看到工作空间 2: %+v", m)
	}
	if m := c.Workspace(2); m.Inflight != 1 || len(m.Models) != 1 || m.Models[0].ID != 99 || m.Providers[0].ID != 9 {
		t.Fatalf("工作空间 2 状态错误: %+v", m)
	}
}

func TestSetTargetMovesInflight(t *testing.T) {
	c, _ := newTestCollector()
	tr := c.BeginCall(1)
	tr.SetTarget(1, 10)
	tr.SetTarget(2, 20) // 降级
	m := c.Workspace(1)
	if len(m.Models) != 1 || m.Models[0].ID != 20 || m.Models[0].Inflight != 1 {
		t.Fatalf("降级后并发应转移到备用模型: %+v", m.Models)
	}
	e := ev(domain.CallSuccess, 20)
	e.FallbackUsed = true
	tr.Finish(e)
	m = c.Workspace(1)
	if m.W5.Fallback != 1 || *m.W5.FallbackRate != 1 {
		t.Fatalf("降级统计错误: %+v", m.W5)
	}
	for _, e := range append(m.Models, m.Providers...) {
		if e.Inflight != 0 {
			t.Fatalf("结束后并发应归零: %+v", e)
		}
	}
}

func TestTTFBOnlyForStreamSuccess(t *testing.T) {
	c, _ := newTestCollector()
	e := ev(domain.CallSuccess, 900)
	e.Stream, e.FirstByteMS = true, 120
	c.BeginCall(1).Finish(e)
	c.BeginCall(1).Finish(ev(domain.CallSuccess, 300)) // 非流式
	w := c.Workspace(1).W5
	if w.TTFBP50MS == nil || *w.TTFBP50MS != 120 {
		t.Fatalf("首字延迟错误: %v", w.TTFBP50MS)
	}
}

func TestAvgConcurrency(t *testing.T) {
	c, ck := newTestCollector() // 10:00:30
	tr := c.BeginCall(1)
	ck.add(20 * time.Second) // 10:00:50
	tr.Finish(ev(domain.CallSuccess, 20000))
	s := c.Workspace(1).Series
	got := s[59].AvgConcurrency // 当前分钟已过 50s，并发 1 持续 20s
	if got < 0.39 || got > 0.41 {
		t.Fatalf("平均并发应约 0.4，得到 %v", got)
	}
}

func TestSeriesCapFoldsIntoOther(t *testing.T) {
	c, _ := newTestCollector()
	for i := int64(1); i <= maxSeries+50; i++ {
		c.BeginCall(i).Finish(ev(domain.CallSuccess, 1))
	}
	if n := len(c.series); n > maxSeries+2 {
		t.Fatalf("序列数应受限，得到 %d", n)
	}
}
