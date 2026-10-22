package eval

import (
	"context"
	"fmt"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

// ReportUsecase 对比报告、逐条对比、人工评分与发布。
type ReportUsecase struct {
	tasks     port.EvalTaskRepository
	datasets  port.EvalDatasetRepository
	results   port.EvalResultRepository
	publisher port.SceneVersionPublisher
}

func NewReportUsecase(tasks port.EvalTaskRepository, datasets port.EvalDatasetRepository, results port.EvalResultRepository, publisher port.SceneVersionPublisher) *ReportUsecase {
	return &ReportUsecase{tasks: tasks, datasets: datasets, results: results, publisher: publisher}
}

// CandidateReport 单个配置的汇总指标及相对基线差值。
type CandidateReport struct {
	Candidate        domain.EvalCandidate `json:"-"`
	Stat             domain.CandidateStat `json:"-"`
	PassRate         *float64             // 通过数 / 总数
	FormatRate       *float64             // 格式合法数 / 已判定数
	FailRate         *float64
	DiffAvgScore     *float64 // 候选 - 基线；基线自身为空
	DiffPassRate     *float64
	DiffFailRate     *float64
	DiffAvgLatencyMS *float64
	DiffTokens       *int64
}

// Report 对比报告。
type Report struct {
	Task    domain.EvalTask
	Configs []CandidateReport
}

func ratio(n, d int64) *float64 {
	if d <= 0 {
		return nil
	}
	v := float64(n) / float64(d)
	return &v
}

func sub(a, b *float64) *float64 {
	if a == nil || b == nil {
		return nil
	}
	v := *a - *b
	return &v
}

func (u *ReportUsecase) loadTask(ctx context.Context, id int64) (*domain.EvalTask, []domain.EvalCandidate, error) {
	t, err := u.tasks.Get(ctx, id)
	if err != nil {
		return nil, nil, mapErr(err, "评测任务不存在", "")
	}
	cs, err := u.tasks.Candidates(ctx, id)
	if err != nil {
		return nil, nil, apperr.Internal(err)
	}
	return t, cs, nil
}

// Report 汇总指标：失败条目计入失败率，不计入质量分均值与延迟；通过率分母为该配置全部条目。
func (u *ReportUsecase) Report(ctx context.Context, taskID int64) (*Report, error) {
	t, cs, err := u.loadTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	stats, err := u.results.Aggregate(ctx, taskID, t.Config.PassScore)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	byID := map[int64]domain.CandidateStat{}
	for _, s := range stats {
		byID[s.CandidateID] = s
	}
	rep := &Report{Task: *t}
	var base *CandidateReport
	for _, c := range cs {
		s := byID[c.ID]
		s.CandidateID = c.ID
		cr := CandidateReport{
			Candidate: c, Stat: s, PassRate: ratio(s.Passed, s.Total), FormatRate: ratio(s.FormatOK, s.FormatKnown), FailRate: ratio(s.Failed, s.Total),
		}
		rep.Configs = append(rep.Configs, cr)
		if c.Kind == domain.CandidateBaseline {
			base = &rep.Configs[len(rep.Configs)-1]
		}
	}
	if base != nil {
		for i := range rep.Configs {
			c := &rep.Configs[i]
			if c.Candidate.Kind == domain.CandidateBaseline {
				continue
			}
			c.DiffAvgScore = sub(c.Stat.AvgScore, base.Stat.AvgScore)
			c.DiffPassRate = sub(c.PassRate, base.PassRate)
			c.DiffFailRate = sub(c.FailRate, base.FailRate)
			if c.Stat.Success > 0 && base.Stat.Success > 0 {
				d := c.Stat.AvgLatencyMS - base.Stat.AvgLatencyMS
				c.DiffAvgLatencyMS = &d
			}
			tok := c.Stat.PromptTokens + c.Stat.CompletionTokens - base.Stat.PromptTokens - base.Stat.CompletionTokens
			c.DiffTokens = &tok
		}
	}
	return rep, nil
}

// CompareRow 一个条目在各配置下的结果。
type CompareRow struct {
	Item    domain.EvalItem
	Results map[int64]domain.EvalResult // key = candidateID
}

// Compare 逐条并排对比；filter: ""|failed|reviewed|worse_than_baseline。
func (u *ReportUsecase) Compare(ctx context.Context, taskID int64, filter string, page, size int) ([]CompareRow, int64, error) {
	if _, err := u.tasks.Get(ctx, taskID); err != nil {
		return nil, 0, mapErr(err, "评测任务不存在", "")
	}
	switch filter {
	case "", "failed", "reviewed", "worse_than_baseline":
	default:
		return nil, 0, apperr.BadRequest("filter 取值：failed / reviewed / worse_than_baseline")
	}
	ids, total, err := u.results.CompareItems(ctx, taskID, filter, page, size)
	if err != nil {
		return nil, 0, apperr.Internal(err)
	}
	if len(ids) == 0 {
		return nil, total, nil
	}
	items, err := u.datasets.GetItemsByIDs(ctx, ids)
	if err != nil {
		return nil, 0, apperr.Internal(err)
	}
	rs, err := u.results.ByItems(ctx, taskID, ids)
	if err != nil {
		return nil, 0, apperr.Internal(err)
	}
	itemByID := map[int64]domain.EvalItem{}
	for _, it := range items {
		itemByID[it.ID] = it
	}
	rows := make([]CompareRow, 0, len(ids))
	idx := map[int64]int{}
	for _, id := range ids {
		idx[id] = len(rows)
		rows = append(rows, CompareRow{Item: itemByID[id], Results: map[int64]domain.EvalResult{}})
	}
	for _, r := range rs {
		rows[idx[r.ItemID]].Results[r.CandidateID] = r
	}
	return rows, total, nil
}

// Score 人工打分（覆盖自动分）；score 为空表示撤销人工分。任务运行中也允许。
func (u *ReportUsecase) Score(ctx context.Context, taskID, resultID int64, score *float64, note string) (*domain.EvalResult, error) {
	if score != nil && (*score < 0 || *score > 100) {
		return nil, apperr.BadRequest("分数取值范围 0~100")
	}
	if _, err := u.tasks.Get(ctx, taskID); err != nil {
		return nil, mapErr(err, "评测任务不存在", "")
	}
	r, err := u.results.SetManual(ctx, taskID, resultID, score, reqctx.Operator(ctx), note)
	return r, mapErr(err, "回放结果不存在", "")
}

// PublishResult 发布结果。
type PublishResult struct {
	Version   *domain.SceneVersion
	Created   bool // 本次是否新建了版本
	Activated bool
}

// Publish 将候选发布为 Scene 新版本（仅已完成的任务）；候选本身是已有版本时不重复创建，仅可设为生效。
func (u *ReportUsecase) Publish(ctx context.Context, taskID, candidateID int64, activate bool) (*PublishResult, error) {
	t, err := u.tasks.Get(ctx, taskID)
	if err != nil {
		return nil, mapErr(err, "评测任务不存在", "")
	}
	if t.Status != domain.TaskCompleted {
		return nil, apperr.Conflict("仅已完成的评测任务可以发布，当前状态：" + t.Status)
	}
	c, err := u.tasks.Candidate(ctx, taskID, candidateID)
	if err != nil {
		return nil, mapErr(err, "候选不存在", "")
	}
	if c.Kind != domain.CandidateCandidate {
		return nil, apperr.BadRequest("基线无需发布")
	}

	res := &PublishResult{}
	switch {
	case c.SceneVersionID != nil:
		// 候选即已有版本：不重复创建
		if !activate {
			return nil, apperr.BadRequest("该候选对应已有版本，无需发布；如需上线请勾选「设为生效」")
		}
		res.Version = &domain.SceneVersion{ID: *c.SceneVersionID, SceneID: t.SceneID}
	case c.PublishedVersionID != nil:
		return nil, apperr.Conflict("该候选已发布过")
	default:
		remark := fmt.Sprintf("来自评测任务 #%d 候选「%s」", t.ID, c.Name)
		v, err := u.publisher.Publish(ctx, t.SceneID, c.Config, remark)
		if err != nil {
			return nil, err
		}
		if err := u.tasks.SetCandidatePublished(ctx, taskID, candidateID, v.ID); err != nil {
			return nil, apperr.Internal(err)
		}
		res.Version, res.Created = v, true
	}
	if activate {
		if err := u.publisher.Activate(ctx, t.SceneID, res.Version.ID); err != nil {
			return nil, err
		}
		res.Activated = true
	}
	return res, nil
}
