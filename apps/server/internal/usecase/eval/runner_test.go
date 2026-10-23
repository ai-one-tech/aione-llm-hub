package eval

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

type countInvoker struct {
	calls atomic.Int32
	fail  func(req ChatRequest) error
}

func (c *countInvoker) Chat(_ context.Context, req ChatRequest) (*ChatResult, error) {
	c.calls.Add(1)
	if c.fail != nil {
		if err := c.fail(req); err != nil {
			return nil, err
		}
	}
	return &ChatResult{Content: fmt.Sprintf("out-%d", req.ModelID), PromptTokens: 3, CompletionTokens: 2, LatencyMS: 5}, nil
}

func runnerFixture(nItems int) (*Runner, *fakeResults, *fakeLogs, *countInvoker, domain.EvalTask) {
	ds := &fakeDatasets{ds: domain.EvalDataset{ID: 1, SceneID: 5}}
	for i := 0; i < nItems; i++ {
		ds.items = append(ds.items, domain.EvalItem{ID: int64(i + 1), Input: map[string]any{"q": i}})
	}
	ver := int64(11)
	cfgA := domain.CandidateConfig{ModelID: 1, Messages: []domain.PromptMessage{{Role: "user", Content: "{{q}}"}}, Variables: []domain.VariableDef{{Name: "q"}}, TimeoutMS: 1000}
	cfgB := cfgA
	cfgB.ModelID = 2
	tasks := &fakeTasks{cands: []domain.EvalCandidate{
		{ID: 1, Kind: domain.CandidateBaseline, Name: "基线", SceneVersionID: &ver, Config: cfgA},
		{ID: 2, Kind: domain.CandidateCandidate, Name: "候选", Config: cfgB},
	}}
	res := &fakeResults{}
	logs := &fakeLogs{reuse: map[int64]port.LogReuse{}}
	inv := &countInvoker{}
	r := NewRunner(tasks, ds, res, nil, logs, inv, Limits{MaxItems: 500, MaxConcurrency: 4, MaxCalls: 1000, MaxCandidates: 3})
	task := domain.EvalTask{ID: 1, WorkspaceID: 1, DatasetID: 1, CreatedBy: "u", Config: domain.TaskConfig{Concurrency: 3, PassScore: 60}}
	return r, res, logs, inv, task
}

func TestRunnerReplaysAllUnitsWithoutLogs(t *testing.T) {
	r, res, _, inv, task := runnerFixture(5)
	if err := r.execute(context.Background(), task); err != nil {
		t.Fatal(err)
	}
	if len(res.rows) != 10 || inv.calls.Load() != 10 {
		t.Fatalf("5 条 × 2 配置应产生 10 条结果/10 次调用, got rows=%d calls=%d", len(res.rows), inv.calls.Load())
	}
	for _, row := range res.rows {
		if row.Status != domain.ResultSuccess || row.PromptTokens != 3 {
			t.Fatalf("结果不符: %+v", row)
		}
	}
}

func TestRunnerResumesWithoutDuplicates(t *testing.T) {
	r, res, _, inv, task := runnerFixture(3)
	res.done = map[[2]int64]bool{{1, 1}: true, {1, 2}: true, {2, 1}: true} // 已完成 3 个单元
	if err := r.execute(context.Background(), task); err != nil {
		t.Fatal(err)
	}
	if inv.calls.Load() != 3 {
		t.Fatalf("续跑只应处理剩余 3 个单元, got %d 次调用", inv.calls.Load())
	}
	if len(res.rows) != 3 {
		t.Fatalf("新增结果应为 3, got %d", len(res.rows))
	}
}

func TestRunnerSingleFailureDoesNotAbort(t *testing.T) {
	r, res, _, inv, task := runnerFixture(4)
	inv.fail = func(req ChatRequest) error {
		if strings.Contains(req.Messages[0].Content, "2") {
			return fmt.Errorf("boom")
		}
		return nil
	}
	if err := r.execute(context.Background(), task); err != nil {
		t.Fatalf("单条失败不应使任务失败: %v", err)
	}
	failed := 0
	for _, row := range res.rows {
		if row.Status == domain.ResultFailed {
			failed++
		}
	}
	if len(res.rows) != 8 || failed != 2 {
		t.Fatalf("应有 8 条结果其中 2 条失败, got rows=%d failed=%d", len(res.rows), failed)
	}
}

func TestRunnerBaselineReuse(t *testing.T) {
	r, res, logs, inv, task := runnerFixture(3)
	ds := r.datasets.(*fakeDatasets)
	for i := range ds.items {
		id := int64(100 + i)
		ds.items[i].SourceLogID = &id
	}
	logs.reuse[100] = port.LogReuse{ID: 100, VersionID: 11, Status: domain.CallSuccess, Content: "hist", PromptTokens: 9, CompletionTokens: 1}
	logs.reuse[101] = port.LogReuse{ID: 101, VersionID: 99, Status: domain.CallSuccess, Content: "其他版本"} // 版本不一致 → 重跑
	// 102 日志已清理 → 重跑
	if err := r.execute(context.Background(), task); err != nil {
		t.Fatal(err)
	}
	var reused, replayed int
	for _, row := range res.rows {
		if row.CandidateID != 1 {
			continue
		}
		if row.ReusedLogID != nil {
			reused++
			if row.Output != "hist" || row.PromptTokens != 9 {
				t.Fatalf("复用结果不符: %+v", row)
			}
		} else {
			replayed++
		}
	}
	if reused != 1 || replayed != 2 {
		t.Fatalf("基线应复用 1、重跑 2, got reused=%d replayed=%d", reused, replayed)
	}
	if inv.calls.Load() != 2+3 { // 基线重跑 2 + 候选 3
		t.Fatalf("上游调用数应为 5, got %d", inv.calls.Load())
	}
}

func TestRunnerScoringIntegration(t *testing.T) {
	r, res, _, _, task := runnerFixture(2)
	task.Config.Rules = []domain.RuleSpec{{Type: domain.RuleRegex, Pattern: "^out-1$"}}
	if err := r.execute(context.Background(), task); err != nil {
		t.Fatal(err)
	}
	for _, row := range res.rows {
		want := 0.0
		if row.CandidateID == 1 {
			want = 100
		}
		if row.Score == nil || *row.Score != want || row.AutoScore == nil {
			t.Fatalf("候选 %d 评分应为 %v: %+v", row.CandidateID, want, row)
		}
	}
}

func TestRunnerAuthFailuresAbortTask(t *testing.T) {
	r, _, _, inv, task := runnerFixture(20)
	task.Config.Concurrency = 1
	inv.fail = func(ChatRequest) error { return &port.UpstreamError{Status: 401} }
	err := r.execute(context.Background(), task)
	if err == nil || !strings.Contains(err.Error(), "鉴权") {
		t.Fatalf("连续鉴权失败应终止任务: %v", err)
	}
	if inv.calls.Load() >= 20 {
		t.Fatalf("应提前终止，实际调用 %d", inv.calls.Load())
	}
}
