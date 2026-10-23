package eval

import (
	"context"
	"testing"

	"aione-llm-hub/server/internal/domain"
)

func reportFixture(status string) (*ReportUsecase, *fakeTasks, *fakePublisher) {
	ver := int64(12)
	tasks := &fakeTasks{
		task: domain.EvalTask{ID: 1, SceneID: 5, Status: status, Config: domain.TaskConfig{PassScore: 60}},
		cands: []domain.EvalCandidate{
			{ID: 1, Kind: domain.CandidateBaseline, Name: "基线"},
			{ID: 2, Kind: domain.CandidateCandidate, Name: "覆盖候选", Config: domain.CandidateConfig{ModelID: 2}},
			{ID: 3, Kind: domain.CandidateCandidate, Name: "已有版本", SceneVersionID: &ver},
		},
	}
	pub := &fakePublisher{}
	return NewReportUsecase(tasks, &fakeDatasets{}, &fakeResults{}, pub), tasks, pub
}

func TestPublishRequiresCompleted(t *testing.T) {
	u, _, _ := reportFixture(domain.TaskRunning)
	if _, err := u.Publish(ctx(), 1, 2, false); status(err) != 409 {
		t.Fatalf("未完成任务不可发布: %v", err)
	}
}

func TestPublishWithoutActivate(t *testing.T) {
	u, tasks, pub := reportFixture(domain.TaskCompleted)
	r, err := u.Publish(ctx(), 1, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Created || r.Activated || len(pub.activated) != 0 {
		t.Fatalf("不勾选生效时不应激活: %+v", r)
	}
	if pub.remark != "来自评测任务 #1 候选「覆盖候选」" || tasks.published[2] != 100 {
		t.Fatalf("应写备注并回填 publishedVersionId: %q %v", pub.remark, tasks.published)
	}
}

func TestPublishAndActivate(t *testing.T) {
	u, _, pub := reportFixture(domain.TaskCompleted)
	r, err := u.Publish(ctx(), 1, 2, true)
	if err != nil || !r.Activated || len(pub.activated) != 1 || pub.activated[0] != 100 {
		t.Fatalf("应发布并设为生效: %+v %v", r, err)
	}
}

func TestPublishExistingVersionOnlyActivates(t *testing.T) {
	u, _, pub := reportFixture(domain.TaskCompleted)
	if _, err := u.Publish(ctx(), 1, 3, false); status(err) != 400 {
		t.Fatalf("已有版本候选不勾选生效应拒绝: %v", err)
	}
	r, err := u.Publish(ctx(), 1, 3, true)
	if err != nil || r.Created || len(pub.published) != 0 || pub.activated[0] != 12 {
		t.Fatalf("已有版本候选不应新建版本，只设为生效 v12: %+v %v", r, err)
	}
}

func TestPublishBaselineRejectedAndRepublishConflict(t *testing.T) {
	u, tasks, _ := reportFixture(domain.TaskCompleted)
	if _, err := u.Publish(ctx(), 1, 1, false); status(err) != 400 {
		t.Fatal("基线无需发布")
	}
	pid := int64(100)
	tasks.cands[1].PublishedVersionID = &pid
	if _, err := u.Publish(ctx(), 1, 2, false); status(err) != 409 {
		t.Fatal("重复发布应 409")
	}
}

func TestReportMetricsAndDiff(t *testing.T) {
	u, tasks, _ := reportFixture(domain.TaskCompleted)
	res := u.results.(*fakeResults)
	b, c := 70.0, 80.0
	res.stats = []domain.CandidateStat{
		{CandidateID: 1, Total: 10, Success: 10, Passed: 7, AvgScore: &b, FormatKnown: 10, FormatOK: 9, AvgLatencyMS: 100, PromptTokens: 50, CompletionTokens: 50},
		{CandidateID: 2, Total: 10, Success: 8, Failed: 2, Passed: 8, AvgScore: &c, AvgLatencyMS: 80, PromptTokens: 40, CompletionTokens: 30},
	}
	_ = tasks
	rep, err := u.Report(ctx(), 1)
	if err != nil {
		t.Fatal(err)
	}
	base, cand := rep.Configs[0], rep.Configs[1]
	if *base.PassRate != 0.7 || *base.FormatRate != 0.9 || base.DiffAvgScore != nil {
		t.Fatalf("基线指标不符: %+v", base)
	}
	if *cand.FailRate != 0.2 || *cand.DiffAvgScore != 10 || *cand.DiffTokens != -30 || *cand.DiffAvgLatencyMS != -20 {
		t.Fatalf("候选差值不符: %+v", cand)
	}
	if cand.FormatRate != nil {
		t.Fatal("无格式判定时格式合法率应为空")
	}
	if rep.Configs[2].Stat.Total != 0 || rep.Configs[2].PassRate != nil {
		t.Fatal("无结果的配置指标应为空而非 0")
	}
}

func TestManualScoreValidation(t *testing.T) {
	u, _, _ := reportFixture(domain.TaskRunning)
	bad := 120.0
	if _, err := u.Score(ctx(), 1, 1, &bad, ""); status(err) != 400 {
		t.Fatal("分数越界应 400")
	}
	ok := 80.0
	if _, err := u.Score(context.Background(), 1, 1, &ok, "好"); err != nil {
		t.Fatalf("运行中也应允许人工评分: %v", err)
	}
}
