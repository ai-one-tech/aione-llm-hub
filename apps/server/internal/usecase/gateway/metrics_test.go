package gateway

import (
	"context"
	"testing"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/metrics"
	"aione-llm-hub/server/internal/usecase/port"
)

func newMetricsSvc(rt *domain.SceneRuntime, prov port.Provider, rec *recSink) (*Service, *metrics.Collector) {
	svc := newSvc(rt, prov, rec)
	c := metrics.NewCollector()
	svc.SetMetrics(c)
	return svc, c
}

func TestMetricsSuccessFailInterruptedReconcile(t *testing.T) {
	var calls []string
	rec := &recSink{}
	svc, c := newMetricsSvc(runtimeWith(false, 0), fakeProvider{calls: &calls, content: "ok"}, rec)
	for i := 0; i < 3; i++ {
		if err := svc.Execute(context.Background(), in(map[string]any{"text": "x"}, false), &fakeSink{}); err != nil {
			t.Fatal(err)
		}
	}
	failSvc, failC := newMetricsSvc(runtimeWith(false, 0), fakeProvider{calls: &calls, fail: true}, &recSink{})
	_ = failSvc.Execute(context.Background(), in(map[string]any{"text": "x"}, false), &fakeSink{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = svc.Execute(ctx, in(map[string]any{"text": "x"}, false), &fakeSink{})

	w := c.Workspace(key.WorkspaceID)
	// 对账：采集器统计应等于日志记录器收到的事件统计
	var ok, interrupted int64
	for _, e := range rec.evs {
		switch e.Status {
		case domain.CallSuccess:
			ok++
		case domain.CallInterrupted:
			interrupted++
		}
	}
	if w.W5.Calls != int64(len(rec.evs)) || w.W5.Calls-w.W5.Fails-w.W5.Interrupted != ok || w.W5.Interrupted != interrupted {
		t.Fatalf("指标与日志口径不一致: %+v events=%d ok=%d interrupted=%d", w.W5, len(rec.evs), ok, interrupted)
	}
	if fw := failC.Workspace(key.WorkspaceID); fw.W5.Fails != 1 || fw.Inflight != 0 {
		t.Fatalf("失败调用统计错误: %+v", fw.W5)
	}
	if w.Inflight != 0 {
		t.Fatalf("并发应归零: %d", w.Inflight)
	}
}

func TestMetricsFallbackMovesTarget(t *testing.T) {
	var calls []string
	rec := &recSink{}
	svc, c := newMetricsSvc(runtimeWith(true, 0), &switchProvider{calls: &calls, failModel: "primary"}, rec)
	if err := svc.Execute(context.Background(), in(map[string]any{"text": "x"}, false), &fakeSink{}); err != nil {
		t.Fatal(err)
	}
	w := c.Workspace(key.WorkspaceID)
	if w.W5.Fallback != 1 {
		t.Fatalf("应记录一次降级: %+v", w.W5)
	}
	ids := map[int64]int64{}
	for _, m := range w.Models {
		ids[m.ID] = m.Calls5m
	}
	if ids[2] != 1 || ids[1] != 0 {
		t.Fatalf("调用应只计入备用模型: %v", ids)
	}
}

func TestMetricsStreamFirstByte(t *testing.T) {
	var calls []string
	prov := fakeProvider{calls: &calls, stream: &fakeStream{events: [][]byte{[]byte("data: 1\n\n")}, failAt: -1}}
	rec := &recSink{}
	svc, c := newMetricsSvc(runtimeWith(false, 0), prov, rec)
	if err := svc.Execute(context.Background(), in(map[string]any{"text": "x"}, true), &fakeSink{}); err != nil {
		t.Fatal(err)
	}
	if rec.evs[0].FirstByteMS <= 0 {
		t.Fatalf("流式应记录首字延迟: %+v", rec.evs[0])
	}
	if w := c.Workspace(key.WorkspaceID).W5; w.TTFBP50MS == nil {
		t.Fatalf("应有首字延迟分位数: %+v", w)
	}
}

type panicProvider struct{ fakeProvider }

func (panicProvider) Invoke(context.Context, *port.UpstreamRequest) (*port.UpstreamResponse, error) {
	panic("boom")
}

func TestMetricsPanicReleasesInflight(t *testing.T) {
	var calls []string
	svc, c := newMetricsSvc(runtimeWith(false, 0), panicProvider{fakeProvider{calls: &calls}}, &recSink{})
	func() {
		defer func() { _ = recover() }()
		_ = svc.Execute(context.Background(), in(map[string]any{"text": "x"}, false), &fakeSink{})
	}()
	if got := c.Workspace(key.WorkspaceID).Inflight; got != 0 {
		t.Fatalf("panic 后并发应归零: %d", got)
	}
}

func TestMetricsEmbeddings(t *testing.T) {
	var bodies []map[string]any
	svc, c := newMetricsSvc(embRuntime(), embProvider{&bodies}, &recSink{})
	err := svc.Embeddings(context.Background(), EmbeddingInput{Key: key, SceneCode: "s", Body: map[string]any{"input": "你好"}}, &fakeSink{})
	if err != nil {
		t.Fatal(err)
	}
	w := c.Workspace(key.WorkspaceID)
	if w.W5.Calls != 1 || w.W5.PromptTokens != 3 || w.Inflight != 0 {
		t.Fatalf("embeddings 应计入调用与 token 且并发归零: %+v inflight=%d", w.W5, w.Inflight)
	}
}
