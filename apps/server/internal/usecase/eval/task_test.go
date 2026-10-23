package eval

import (
	"context"
	"testing"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
)

func baseVersion() *domain.SceneVersion {
	return &domain.SceneVersion{
		ID: 11, VersionNo: 3, ModelID: 1,
		Messages:  []domain.PromptMessage{{Role: "user", Content: "{{q}}"}},
		Variables: []domain.VariableDef{{Name: "q", Required: true}},
		TimeoutMS: 30000,
	}
}

func newTaskFixture(nItems int) (*TaskUsecase, *fakeScenes, *fakeTasks) {
	act := int64(11)
	scenes := &fakeScenes{scene: domain.Scene{ID: 5, ActiveVersionID: &act}, versions: map[int64]*domain.SceneVersion{11: baseVersion()}}
	ds := &fakeDatasets{ds: domain.EvalDataset{ID: 1, SceneID: 5}}
	for i := 0; i < nItems; i++ {
		ds.items = append(ds.items, domain.EvalItem{ID: int64(i + 1), Input: map[string]any{"q": i}})
	}
	tasks := &fakeTasks{}
	return NewTaskUsecase(tasks, ds, scenes, Limits{MaxItems: 500, MaxConcurrency: 8, MaxCalls: 100, MaxCandidates: 2}), scenes, tasks
}

func status(err error) int {
	if err == nil {
		return 0
	}
	return apperr.As(err).Status
}

func startStatus(u *TaskUsecase) int  { _, err := u.Start(ctx(), 1); return status(err) }
func cancelStatus(u *TaskUsecase) int { _, err := u.Cancel(ctx(), 1); return status(err) }

func ctx() context.Context {
	return reqctx.WithOperator(reqctx.WithWorkspace(context.Background(), 1), "tester")
}

func modelOverride(id int64) *ConfigOverride { return &ConfigOverride{ModelID: &id} }

func TestEstimateAndDefaultBaseline(t *testing.T) {
	u, _, tasks := newTaskFixture(10)
	in := TaskInput{Name: "t", DatasetID: 1, Candidates: []CandidateInput{{Override: modelOverride(2)}}, Judge: &domain.JudgeSpec{ModelID: 9}, Concurrency: 100}
	v, err := u.Create(ctx(), in)
	if err != nil {
		t.Fatal(err)
	}
	e := v.Estimate
	// 10 条 × (基线1 + 候选1)；评审 10×2
	if e.BaselineMax != 10 || e.CandidateCalls != 10 || e.JudgeCalls != 20 || e.TotalMax != 40 {
		t.Fatalf("预估不符: %+v", e)
	}
	if e.Concurrency != 8 {
		t.Fatalf("并发应收敛到上限 8, got %d", e.Concurrency)
	}
	if tasks.created.TotalCount != 20 {
		t.Fatalf("总工作量应为 条目×配置=20, got %d", tasks.created.TotalCount)
	}
	if len(v.Candidates) != 2 || v.Candidates[0].Kind != domain.CandidateBaseline || *v.Candidates[0].SceneVersionID != 11 {
		t.Fatalf("基线应默认为生效版本 v11: %+v", v.Candidates[0])
	}
	if v.Candidates[1].SceneVersionID != nil {
		t.Fatal("覆盖后的候选不应关联已有版本")
	}
}

func TestRejectOverCallLimit(t *testing.T) {
	u, _, _ := newTaskFixture(40) // 40×2 + 评审 80 = 160 > 100
	_, err := u.Create(ctx(), TaskInput{Name: "t", DatasetID: 1, Candidates: []CandidateInput{{Override: modelOverride(2)}}, Judge: &domain.JudgeSpec{ModelID: 9}})
	if status(err) != 400 {
		t.Fatalf("超过总调用量上限应 400: %v", err)
	}
}

func TestRejectTooManyCandidates(t *testing.T) {
	u, _, _ := newTaskFixture(1)
	cs := []CandidateInput{{Override: modelOverride(2)}, {Override: modelOverride(3)}, {Override: modelOverride(4)}}
	if _, err := u.Create(ctx(), TaskInput{Name: "t", DatasetID: 1, Candidates: cs}); status(err) != 400 {
		t.Fatal("候选数超限应 400")
	}
}

func TestNoActiveVersionNeedsBaseline(t *testing.T) {
	u, scenes, _ := newTaskFixture(1)
	scenes.scene.ActiveVersionID = nil
	_, err := u.Create(ctx(), TaskInput{Name: "t", DatasetID: 1, Candidates: []CandidateInput{{Override: modelOverride(2)}}})
	if status(err) != 400 {
		t.Fatalf("无生效版本且未指定基线应拒绝: %v", err)
	}
	vid := int64(11)
	if _, err := u.Create(ctx(), TaskInput{Name: "t", DatasetID: 1, BaselineVersionID: &vid, Candidates: []CandidateInput{{Override: modelOverride(2)}}}); err != nil {
		t.Fatalf("显式基线应通过: %v", err)
	}
}

func TestDisabledModelRejected(t *testing.T) {
	u, scenes, _ := newTaskFixture(1)
	scenes.unusable = map[int64]bool{2: true}
	_, err := u.Create(ctx(), TaskInput{Name: "t", DatasetID: 1, Candidates: []CandidateInput{{Override: modelOverride(2)}}})
	if status(err) != 400 {
		t.Fatalf("停用模型不可作为候选: %v", err)
	}
}

func TestJudgeModelMustDiffer(t *testing.T) {
	u, _, _ := newTaskFixture(1)
	// 基线用模型 1；评审用 1 → 拒绝
	_, err := u.Create(ctx(), TaskInput{Name: "t", DatasetID: 1, Candidates: []CandidateInput{{Override: modelOverride(2)}}, Judge: &domain.JudgeSpec{ModelID: 1}})
	if status(err) != 400 {
		t.Fatalf("评审模型与被测模型相同应拒绝: %v", err)
	}
	// 评审用候选的模型 → 拒绝
	_, err = u.Create(ctx(), TaskInput{Name: "t", DatasetID: 1, Candidates: []CandidateInput{{Override: modelOverride(2)}}, Judge: &domain.JudgeSpec{ModelID: 2}})
	if status(err) != 400 {
		t.Fatalf("评审模型与候选模型相同应拒绝: %v", err)
	}
}

func TestCandidateFromExistingVersionKeepsLink(t *testing.T) {
	u, scenes, _ := newTaskFixture(1)
	v2 := baseVersion()
	v2.ID, v2.VersionNo, v2.ModelID = 12, 4, 2
	scenes.versions[12] = v2
	vid := int64(12)
	v, err := u.Create(ctx(), TaskInput{Name: "t", DatasetID: 1, Candidates: []CandidateInput{{VersionID: &vid}}})
	if err != nil {
		t.Fatal(err)
	}
	if c := v.Candidates[1]; c.SceneVersionID == nil || *c.SceneVersionID != 12 || c.Name != "v4" || c.Config.ModelID != 2 {
		t.Fatalf("候选应展开版本 v4: %+v", c)
	}
}

func TestStateMachineGuards(t *testing.T) {
	u, _, tasks := newTaskFixture(1)
	tasks.task = domain.EvalTask{ID: 1, Status: domain.TaskCompleted}
	if startStatus(u) != 409 {
		t.Fatal("终态任务不可启动")
	}
	if cancelStatus(u) != 409 {
		t.Fatal("终态任务不可取消")
	}
	tasks.task.Status = domain.TaskRunning
	if status(u.Delete(ctx(), 1)) != 409 {
		t.Fatal("运行中任务不可删除")
	}
	tasks.task.Status = domain.TaskPending
	if _, err := u.Start(ctx(), 1); err != nil {
		t.Fatalf("待执行任务可启动: %v", err)
	}
	tasks.task.Status = domain.TaskCancelled
	if err := u.Delete(ctx(), 1); err != nil {
		t.Fatalf("已取消任务可删除: %v", err)
	}
}
