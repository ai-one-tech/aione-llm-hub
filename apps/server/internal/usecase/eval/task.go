package eval

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

// Limits 评测硬上限。
type Limits struct {
	MaxItems       int
	MaxConcurrency int
	MaxCalls       int
	MaxCandidates  int
}

const (
	defaultConcurrency = 4
	defaultPassScore   = 60
)

// ConfigOverride 在基线（或指定版本）之上覆盖候选配置；nil 表示不改。
type ConfigOverride struct {
	Messages        []domain.PromptMessage
	Variables       []domain.VariableDef
	Params          map[string]any
	ModelID         *int64
	FallbackModelID *int64
	ClearFallback   bool
	TimeoutMS       *int32
	RetryTimes      *int32
}

// CandidateInput 候选方案：指定已有版本，和/或覆盖部分配置。
type CandidateInput struct {
	Name      string
	VersionID *int64
	Override  *ConfigOverride
}

// TaskInput 创建任务 / 预估的入参。
type TaskInput struct {
	Name              string
	DatasetID         int64
	BaselineVersionID *int64
	Candidates        []CandidateInput
	Concurrency       int
	PassScore         float64
	Rules             []domain.RuleSpec
	RuleWeight        float64
	Judge             *domain.JudgeSpec
}

// Estimate 调用量预估。
type Estimate struct {
	Items          int `json:"items"`
	Configs        int `json:"configs"`
	BaselineMax    int `json:"baselineMax"`    // 基线全部重跑的上界
	BaselineMin    int `json:"baselineMin"`    // 可复用来源日志时的下界
	CandidateCalls int `json:"candidateCalls"` // 候选回放
	JudgeCalls     int `json:"judgeCalls"`     // LLM 评审
	TotalMax       int `json:"totalMax"`
	TotalMin       int `json:"totalMin"`
	Concurrency    int `json:"concurrency"` // 实际生效并发
}

// TaskUsecase 评测任务管理（工作空间取自 ctx）。
type TaskUsecase struct {
	tasks    port.EvalTaskRepository
	datasets port.EvalDatasetRepository
	scenes   port.SceneRepository
	limits   Limits
}

func NewTaskUsecase(tasks port.EvalTaskRepository, datasets port.EvalDatasetRepository, scenes port.SceneRepository, limits Limits) *TaskUsecase {
	return &TaskUsecase{tasks: tasks, datasets: datasets, scenes: scenes, limits: limits}
}

func (o *ConfigOverride) apply(c *domain.CandidateConfig) {
	if o == nil {
		return
	}
	if o.Messages != nil {
		c.Messages = o.Messages
	}
	if o.Variables != nil {
		c.Variables = o.Variables
	}
	if o.Params != nil {
		c.Params = o.Params
	}
	if o.ModelID != nil {
		c.ModelID = *o.ModelID
	}
	if o.ClearFallback {
		c.FallbackModelID = nil
	}
	if o.FallbackModelID != nil {
		c.FallbackModelID = o.FallbackModelID
	}
	if o.TimeoutMS != nil {
		c.TimeoutMS = *o.TimeoutMS
	}
	if o.RetryTimes != nil {
		c.RetryTimes = *o.RetryTimes
	}
}

// validateConfig 校验候选配置：模板、模型可用性、降级、超时与重试。
func (u *TaskUsecase) validateConfig(ctx context.Context, label string, c *domain.CandidateConfig) error {
	if err := domain.ValidateTemplate(c.Messages, c.Variables); err != nil {
		return apperr.BadRequest(label + "：" + err.Error())
	}
	if c.TimeoutMS <= 0 {
		c.TimeoutMS = 60000
	}
	if c.RetryTimes < 0 || c.RetryTimes > 5 {
		return apperr.BadRequest(label + "：retryTimes 取值范围 0~5")
	}
	ok, err := u.scenes.ModelUsable(ctx, c.ModelID)
	if err != nil {
		return apperr.Internal(err)
	}
	if !ok {
		return apperr.BadRequest(label + "：模型不存在或已停用")
	}
	if c.FallbackModelID != nil {
		if *c.FallbackModelID == c.ModelID {
			return apperr.BadRequest(label + "：降级模型不能与主模型相同")
		}
		if ok, err := u.scenes.ModelUsable(ctx, *c.FallbackModelID); err != nil {
			return apperr.Internal(err)
		} else if !ok {
			return apperr.BadRequest(label + "：降级模型不存在或已停用")
		}
	}
	return nil
}

func (u *TaskUsecase) validateScoring(ctx context.Context, in *TaskInput, cands []domain.EvalCandidate) error {
	for _, r := range in.Rules {
		switch r.Type {
		case domain.RuleJSONValid, domain.RuleEqualsExpected, domain.RuleContainsExpected:
		case domain.RuleRequiredFields:
			if len(r.Fields) == 0 {
				return apperr.BadRequest("required_fields 规则需要至少一个字段")
			}
		case domain.RuleRegex:
			if _, err := regexp.Compile(r.Pattern); err != nil {
				return apperr.BadRequest("正则非法：" + err.Error())
			}
		default:
			return apperr.BadRequest("未知规则类型：" + r.Type)
		}
	}
	if in.Judge == nil {
		return nil
	}
	ok, err := u.scenes.ModelUsable(ctx, in.Judge.ModelID)
	if err != nil {
		return apperr.Internal(err)
	}
	if !ok {
		return apperr.BadRequest("评审模型不存在或已停用")
	}
	for _, c := range cands {
		if c.Config.ModelID == in.Judge.ModelID || (c.Config.FallbackModelID != nil && *c.Config.FallbackModelID == in.Judge.ModelID) {
			return apperr.BadRequest(fmt.Sprintf("评审模型不能与被评测配置「%s」所用模型相同", c.Name))
		}
	}
	return nil
}

type prepared struct {
	task  domain.EvalTask
	cands []domain.EvalCandidate
	est   Estimate
}

func (u *TaskUsecase) prepare(ctx context.Context, in TaskInput) (*prepared, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, apperr.BadRequest("任务名称不能为空")
	}
	ds, err := u.datasets.Get(ctx, in.DatasetID)
	if err != nil {
		return nil, mapErr(err, "评测集不存在", "")
	}
	scene, err := u.scenes.Get(ctx, ds.SceneID)
	if err != nil {
		return nil, mapErr(err, "Scene 不存在", "")
	}
	if n := len(in.Candidates); n == 0 || n > u.limits.MaxCandidates {
		return nil, apperr.BadRequest(fmt.Sprintf("候选数量需在 1~%d 之间", u.limits.MaxCandidates))
	}

	baseID := in.BaselineVersionID
	if baseID == nil {
		baseID = scene.ActiveVersionID
	}
	if baseID == nil {
		return nil, apperr.BadRequest("Scene 尚无生效版本，请显式指定基线版本")
	}
	baseVer, err := u.scenes.GetVersion(ctx, scene.ID, *baseID)
	if err != nil {
		return nil, mapErr(err, "基线版本不存在", "")
	}
	baseCfg := domain.FromVersion(baseVer)
	if err := u.validateConfig(ctx, "基线", &baseCfg); err != nil {
		return nil, err
	}
	cands := []domain.EvalCandidate{{
		Kind: domain.CandidateBaseline, Name: fmt.Sprintf("基线 v%d", baseVer.VersionNo), SceneVersionID: &baseVer.ID, Config: baseCfg,
	}}

	for i, ci := range in.Candidates {
		cfg := baseCfg
		var verID *int64
		label := ci.Name
		if ci.VersionID != nil {
			v, err := u.scenes.GetVersion(ctx, scene.ID, *ci.VersionID)
			if err != nil {
				return nil, mapErr(err, fmt.Sprintf("候选 %d 引用的版本不存在", i+1), "")
			}
			cfg, verID = domain.FromVersion(v), &v.ID
			if strings.TrimSpace(label) == "" {
				label = fmt.Sprintf("v%d", v.VersionNo)
			}
		}
		if ci.Override != nil {
			ci.Override.apply(&cfg)
			verID = nil // 覆盖后不再等同于任何已有版本
		}
		if strings.TrimSpace(label) == "" {
			label = fmt.Sprintf("候选 %d", i+1)
		}
		if err := u.validateConfig(ctx, label, &cfg); err != nil {
			return nil, err
		}
		cands = append(cands, domain.EvalCandidate{Kind: domain.CandidateCandidate, Name: label, SceneVersionID: verID, Config: cfg})
	}
	if err := u.validateScoring(ctx, &in, cands); err != nil {
		return nil, err
	}

	items, err := u.datasets.ListAllItems(ctx, in.DatasetID, u.limits.MaxItems+1)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if len(items) == 0 {
		return nil, apperr.BadRequest("评测集没有条目")
	}
	if len(items) > u.limits.MaxItems {
		return nil, apperr.BadRequest(fmt.Sprintf("评测集条目数超过上限 %d", u.limits.MaxItems))
	}

	conc := in.Concurrency
	if conc <= 0 {
		conc = min(defaultConcurrency, u.limits.MaxConcurrency)
	}
	conc = min(conc, u.limits.MaxConcurrency)
	pass := in.PassScore
	if pass <= 0 {
		pass = defaultPassScore
	}
	if pass > 100 {
		return nil, apperr.BadRequest("passScore 取值范围 0~100")
	}

	n := len(items)
	reusable := 0
	for _, it := range items {
		if it.SourceLogID != nil {
			reusable++
		}
	}
	est := Estimate{Items: n, Configs: len(cands), BaselineMax: n, CandidateCalls: n * (len(cands) - 1), Concurrency: conc}
	est.BaselineMin = n - reusable
	if in.Judge != nil {
		est.JudgeCalls = n * len(cands)
	}
	est.TotalMax = est.BaselineMax + est.CandidateCalls + est.JudgeCalls
	est.TotalMin = est.BaselineMin + est.CandidateCalls + est.JudgeCalls
	if est.TotalMax > u.limits.MaxCalls {
		return nil, apperr.BadRequest(fmt.Sprintf("预估调用量 %d 超过单任务上限 %d，请减少条目、候选或评审", est.TotalMax, u.limits.MaxCalls))
	}

	cfg := domain.TaskConfig{Concurrency: conc, PassScore: pass, Rules: in.Rules, RuleWeight: in.RuleWeight, Judge: in.Judge}
	return &prepared{
		task:  domain.EvalTask{DatasetID: ds.ID, SceneID: scene.ID, Name: name, TotalCount: int32(n * len(cands)), Config: cfg, CreatedBy: reqctx.Operator(ctx)},
		cands: cands, est: est,
	}, nil
}

// Estimate 预估调用量，不创建任务。
func (u *TaskUsecase) Estimate(ctx context.Context, in TaskInput) (*Estimate, error) {
	p, err := u.prepare(ctx, in)
	if err != nil {
		return nil, err
	}
	return &p.est, nil
}

// TaskView 任务及其候选。
type TaskView struct {
	Task       domain.EvalTask
	Candidates []domain.EvalCandidate
	Estimate   *Estimate
}

// Create 校验并创建任务（待执行）。
func (u *TaskUsecase) Create(ctx context.Context, in TaskInput) (*TaskView, error) {
	p, err := u.prepare(ctx, in)
	if err != nil {
		return nil, err
	}
	t, cs, err := u.tasks.Create(ctx, &p.task, p.cands)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return &TaskView{Task: *t, Candidates: cs, Estimate: &p.est}, nil
}

func (u *TaskUsecase) Get(ctx context.Context, id int64) (*TaskView, error) {
	t, err := u.tasks.Get(ctx, id)
	if err != nil {
		return nil, mapErr(err, "评测任务不存在", "")
	}
	cs, err := u.tasks.Candidates(ctx, id)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return &TaskView{Task: *t, Candidates: cs}, nil
}

func (u *TaskUsecase) List(ctx context.Context, datasetID *int64, page, size int) ([]port.EvalTaskListItem, int64, error) {
	out, total, err := u.tasks.List(ctx, datasetID, page, size)
	if err != nil {
		return nil, 0, apperr.Internal(err)
	}
	return out, total, nil
}

// Start pending→running，由调度器随后接管执行。
func (u *TaskUsecase) Start(ctx context.Context, id int64) (*TaskView, error) {
	t, err := u.tasks.Get(ctx, id)
	if err != nil {
		return nil, mapErr(err, "评测任务不存在", "")
	}
	if !domain.CanTransition(t.Status, domain.TaskRunning) {
		return nil, apperr.Conflict("仅待执行的任务可以启动，当前状态：" + t.Status)
	}
	ok, err := u.tasks.Start(ctx, id)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if !ok {
		return nil, apperr.Conflict("任务状态已变化，请刷新后重试")
	}
	return u.Get(ctx, id)
}

// Cancel 取消待执行/运行中的任务；进行中的上游调用由调度器在下一次心跳时中断。
func (u *TaskUsecase) Cancel(ctx context.Context, id int64) (*TaskView, error) {
	t, err := u.tasks.Get(ctx, id)
	if err != nil {
		return nil, mapErr(err, "评测任务不存在", "")
	}
	if !domain.CanTransition(t.Status, domain.TaskCancelled) {
		return nil, apperr.Conflict("任务已结束，无法取消，当前状态：" + t.Status)
	}
	ok, err := u.tasks.Cancel(ctx, id)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if !ok {
		return nil, apperr.Conflict("任务状态已变化，请刷新后重试")
	}
	return u.Get(ctx, id)
}

// Delete 删除任务：物理删除回放结果，逻辑删除任务与候选；运行中不可删除。
func (u *TaskUsecase) Delete(ctx context.Context, id int64) error {
	t, err := u.tasks.Get(ctx, id)
	if err != nil {
		return mapErr(err, "评测任务不存在", "")
	}
	if t.Status == domain.TaskRunning {
		return apperr.Conflict("运行中的任务不可删除，请先取消")
	}
	return mapErr(u.tasks.Delete(ctx, id), "评测任务不存在", "")
}
