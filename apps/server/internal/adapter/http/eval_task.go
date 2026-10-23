package http

import (
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/eval"
)

// ConfigOverrideDTO 在基线/指定版本之上覆盖的候选配置，字段为空表示沿用。
type ConfigOverrideDTO struct {
	PromptTemplate  []domain.PromptMessage `json:"promptTemplate"`
	VariableDefs    []domain.VariableDef   `json:"variableDefs"`
	Params          map[string]any         `json:"params"`
	ModelID         *int64                 `json:"modelId"`
	FallbackModelID *int64                 `json:"fallbackModelId"`
	ClearFallback   bool                   `json:"clearFallback"`
	TimeoutMs       *int32                 `json:"timeoutMs"`
	RetryTimes      *int32                 `json:"retryTimes"`
}

// EvalCandidateRequest 候选方案。
type EvalCandidateRequest struct {
	Name      string             `json:"name"`
	VersionID *int64             `json:"versionId"`
	Override  *ConfigOverrideDTO `json:"override"`
}

// EvalTaskRequest 创建任务 / 预估。
type EvalTaskRequest struct {
	Name              string                 `json:"name"`
	DatasetID         int64                  `json:"datasetId" binding:"required"`
	BaselineVersionID *int64                 `json:"baselineVersionId"`
	Candidates        []EvalCandidateRequest `json:"candidates" binding:"required"`
	Concurrency       int                    `json:"concurrency"`
	PassScore         float64                `json:"passScore"`
	Rules             []domain.RuleSpec      `json:"rules"`
	RuleWeight        float64                `json:"ruleWeight"`
	Judge             *domain.JudgeSpec      `json:"judge"`
}

// EvalConfigDTO 候选/基线配置快照。
type EvalConfigDTO struct {
	PromptTemplate  []domain.PromptMessage `json:"promptTemplate"`
	VariableDefs    []domain.VariableDef   `json:"variableDefs"`
	Params          map[string]any         `json:"params"`
	ModelID         int64                  `json:"modelId"`
	FallbackModelID *int64                 `json:"fallbackModelId"`
	TimeoutMs       int32                  `json:"timeoutMs"`
	RetryTimes      int32                  `json:"retryTimes"`
}

// EvalCandidateDTO 候选响应。
type EvalCandidateDTO struct {
	ID                 int64         `json:"id"`
	Kind               string        `json:"kind"`
	Name               string        `json:"name"`
	SceneVersionID     *int64        `json:"sceneVersionId"`
	PublishedVersionID *int64        `json:"publishedVersionId"`
	Config             EvalConfigDTO `json:"config"`
}

// EvalTaskConfigDTO 任务配置。
type EvalTaskConfigDTO struct {
	Concurrency int               `json:"concurrency"`
	PassScore   float64           `json:"passScore"`
	Rules       []domain.RuleSpec `json:"rules"`
	RuleWeight  float64           `json:"ruleWeight"`
	Judge       *domain.JudgeSpec `json:"judge"`
}

// EvalTaskDTO 任务响应。
type EvalTaskDTO struct {
	ID          int64              `json:"id"`
	Name        string             `json:"name"`
	DatasetID   int64              `json:"datasetId"`
	DatasetName string             `json:"datasetName,omitempty"`
	SceneID     int64              `json:"sceneId"`
	SceneCode   string             `json:"sceneCode,omitempty"`
	Status      string             `json:"status"`
	TotalCount  int32              `json:"totalCount"`
	DoneCount   int32              `json:"doneCount"`
	ErrorMsg    string             `json:"errorMsg"`
	Config      EvalTaskConfigDTO  `json:"config"`
	StartedAt   *time.Time         `json:"startedAt"`
	FinishedAt  *time.Time         `json:"finishedAt"`
	CreatedBy   string             `json:"createdBy"`
	CreatedAt   time.Time          `json:"createdAt"`
	Candidates  []EvalCandidateDTO `json:"candidates,omitempty"`
	Estimate    *eval.Estimate     `json:"estimate,omitempty"`
}

// EvalTaskPageDTO 任务分页。
type EvalTaskPageDTO struct {
	Total    int64         `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"pageSize"`
	Items    []EvalTaskDTO `json:"items"`
}

// EvalConfigReportDTO 单个配置的汇总指标及相对基线差值。
type EvalConfigReportDTO struct {
	CandidateID      int64    `json:"candidateId"`
	Kind             string   `json:"kind"`
	Name             string   `json:"name"`
	Total            int64    `json:"total"`
	Success          int64    `json:"success"`
	Failed           int64    `json:"failed"`
	AvgScore         *float64 `json:"avgScore"`
	PassRate         *float64 `json:"passRate"`
	FormatRate       *float64 `json:"formatRate"`
	FailRate         *float64 `json:"failRate"`
	AvgLatencyMs     float64  `json:"avgLatencyMs"`
	P95LatencyMs     float64  `json:"p95LatencyMs"`
	PromptTokens     int64    `json:"promptTokens"`
	CompletionTokens int64    `json:"completionTokens"`
	JudgeTokens      int64    `json:"judgeTokens"`
	DiffAvgScore     *float64 `json:"diffAvgScore"`
	DiffPassRate     *float64 `json:"diffPassRate"`
	DiffFailRate     *float64 `json:"diffFailRate"`
	DiffAvgLatencyMs *float64 `json:"diffAvgLatencyMs"`
	DiffTokens       *int64   `json:"diffTokens"`
}

// EvalReportDTO 对比报告。
type EvalReportDTO struct {
	TaskID     int64                 `json:"taskId"`
	Status     string                `json:"status"`
	TotalCount int32                 `json:"totalCount"`
	DoneCount  int32                 `json:"doneCount"`
	PassScore  float64               `json:"passScore"`
	Configs    []EvalConfigReportDTO `json:"configs"`
}

// EvalResultDTO 一条回放结果。
type EvalResultDTO struct {
	ID               int64              `json:"id"`
	CandidateID      int64              `json:"candidateId"`
	Output           string             `json:"output"`
	Score            *float64           `json:"score"`
	AutoScore        *float64           `json:"autoScore"`
	ManualScore      *float64           `json:"manualScore"`
	ManualBy         string             `json:"manualBy"`
	ManualAt         *time.Time         `json:"manualAt"`
	ManualNote       string             `json:"manualNote"`
	Detail           domain.ScoreDetail `json:"detail"`
	FormatOK         *bool              `json:"formatOk"`
	ReusedLogID      *int64             `json:"reusedLogId"`
	PromptTokens     int32              `json:"promptTokens"`
	CompletionTokens int32              `json:"completionTokens"`
	LatencyMs        int64              `json:"latencyMs"`
	Status           string             `json:"status"`
	ErrorMsg         string             `json:"errorMsg"`
}

// EvalCompareRowDTO 一个条目在各配置下的结果。
type EvalCompareRowDTO struct {
	Item    EvalItemDTO     `json:"item"`
	Results []EvalResultDTO `json:"results"`
}

// EvalComparePageDTO 逐条对比分页。
type EvalComparePageDTO struct {
	Total    int64               `json:"total"`
	Page     int                 `json:"page"`
	PageSize int                 `json:"pageSize"`
	Items    []EvalCompareRowDTO `json:"items"`
}

// EvalScoreRequest 人工评分；score 为空表示撤销人工分。
type EvalScoreRequest struct {
	Score *float64 `json:"score"`
	Note  string   `json:"note"`
}

// EvalPublishRequest 发布候选。
type EvalPublishRequest struct {
	Activate bool `json:"activate"`
}

// EvalPublishResponse 发布结果。
type EvalPublishResponse struct {
	VersionID int64 `json:"versionId"`
	VersionNo int32 `json:"versionNo"`
	Created   bool  `json:"created"`
	Activated bool  `json:"activated"`
}

func toConfigDTO(c domain.CandidateConfig) EvalConfigDTO {
	return EvalConfigDTO{
		PromptTemplate: c.Messages, VariableDefs: c.Variables, Params: c.Params, ModelID: c.ModelID,
		FallbackModelID: c.FallbackModelID, TimeoutMs: c.TimeoutMS, RetryTimes: c.RetryTimes,
	}
}

func toTaskDTO(t *domain.EvalTask) EvalTaskDTO {
	return EvalTaskDTO{
		ID: t.ID, Name: t.Name, DatasetID: t.DatasetID, SceneID: t.SceneID, Status: t.Status, TotalCount: t.TotalCount,
		DoneCount: t.DoneCount, ErrorMsg: t.ErrorMsg, StartedAt: t.StartedAt, FinishedAt: t.FinishedAt,
		CreatedBy: t.CreatedBy, CreatedAt: t.CreatedAt,
		Config: EvalTaskConfigDTO{
			Concurrency: t.Config.Concurrency, PassScore: t.Config.PassScore, Rules: t.Config.Rules,
			RuleWeight: t.Config.RuleWeight, Judge: t.Config.Judge,
		},
	}
}

func toTaskViewDTO(v *eval.TaskView) EvalTaskDTO {
	d := toTaskDTO(&v.Task)
	d.Estimate = v.Estimate
	for _, c := range v.Candidates {
		d.Candidates = append(d.Candidates, EvalCandidateDTO{
			ID: c.ID, Kind: c.Kind, Name: c.Name, SceneVersionID: c.SceneVersionID, PublishedVersionID: c.PublishedVersionID,
			Config: toConfigDTO(c.Config),
		})
	}
	return d
}

func toResultDTO(r *domain.EvalResult) EvalResultDTO {
	return EvalResultDTO{
		ID: r.ID, CandidateID: r.CandidateID, Output: r.Output, Score: r.Score, AutoScore: r.AutoScore, ManualScore: r.ManualScore,
		ManualBy: r.ManualBy, ManualAt: r.ManualAt, ManualNote: r.ManualNote, Detail: r.Detail, FormatOK: r.FormatOK,
		ReusedLogID: r.ReusedLogID, PromptTokens: r.PromptTokens, CompletionTokens: r.CompletionTokens, LatencyMs: r.LatencyMS,
		Status: r.Status, ErrorMsg: r.ErrorMsg,
	}
}

func (r EvalTaskRequest) toInput() eval.TaskInput {
	in := eval.TaskInput{
		Name: r.Name, DatasetID: r.DatasetID, BaselineVersionID: r.BaselineVersionID, Concurrency: r.Concurrency,
		PassScore: r.PassScore, Rules: r.Rules, RuleWeight: r.RuleWeight, Judge: r.Judge,
	}
	for _, c := range r.Candidates {
		ci := eval.CandidateInput{Name: c.Name, VersionID: c.VersionID}
		if o := c.Override; o != nil {
			ci.Override = &eval.ConfigOverride{
				Messages: o.PromptTemplate, Variables: o.VariableDefs, Params: o.Params, ModelID: o.ModelID,
				FallbackModelID: o.FallbackModelID, ClearFallback: o.ClearFallback, TimeoutMS: o.TimeoutMs, RetryTimes: o.RetryTimes,
			}
		}
		in.Candidates = append(in.Candidates, ci)
	}
	return in
}

type evalTaskHandler struct {
	tasks  *eval.TaskUsecase
	report *eval.ReportUsecase
}

func bindTask(c *gin.Context) (eval.TaskInput, bool) {
	var req EvalTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("datasetId、candidates 必填"))
		return eval.TaskInput{}, false
	}
	return req.toInput(), true
}

// estimate 预估调用量
//
//	@Summary	预估评测调用量
//	@Description	按与创建相同的规则校验并返回预估，不创建任务
//	@Tags		admin-eval-task
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int				true	"当前工作空间"
//	@Param		body			body		EvalTaskRequest	true	"任务配置"
//	@Success	200				{object}	eval.Estimate
//	@Router		/api/admin/eval-tasks/estimate [post]
func (h *evalTaskHandler) estimate(c *gin.Context) {
	in, ok := bindTask(c)
	if !ok {
		return
	}
	if in.Name == "" {
		in.Name = "estimate"
	}
	e, err := h.tasks.Estimate(c.Request.Context(), in)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, e)
}

// create 创建评测任务
//
//	@Summary	创建评测任务（待执行）
//	@Tags		admin-eval-task
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int				true	"当前工作空间"
//	@Param		body			body		EvalTaskRequest	true	"任务配置"
//	@Success	201				{object}	EvalTaskDTO
//	@Router		/api/admin/eval-tasks [post]
func (h *evalTaskHandler) create(c *gin.Context) {
	in, ok := bindTask(c)
	if !ok {
		return
	}
	v, err := h.tasks.Create(c.Request.Context(), in)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, toTaskViewDTO(v))
}

// list 任务列表
//
//	@Summary	评测任务列表
//	@Tags		admin-eval-task
//	@Produce	json
//	@Param		X-Workspace-Id	header		int	true	"当前工作空间"
//	@Param		datasetId		query		int	false	"按评测集过滤"
//	@Param		page			query		int	false	"页码，默认 1"
//	@Param		pageSize		query		int	false	"每页条数，默认 20"
//	@Success	200				{object}	EvalTaskPageDTO
//	@Router		/api/admin/eval-tasks [get]
func (h *evalTaskHandler) list(c *gin.Context) {
	dsID, err := optInt64(c, "datasetId")
	if err != nil {
		fail(c, err)
		return
	}
	page, size := pageParams(c)
	items, total, err := h.tasks.List(c.Request.Context(), dsID, page, size)
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]EvalTaskDTO, 0, len(items))
	for i := range items {
		d := toTaskDTO(&items[i].EvalTask)
		d.DatasetName, d.SceneCode = items[i].DatasetName, items[i].SceneCode
		out = append(out, d)
	}
	c.JSON(200, EvalTaskPageDTO{Total: total, Page: page, PageSize: size, Items: out})
}

// get 任务详情
//
//	@Summary	评测任务详情（含候选与进度）
//	@Tags		admin-eval-task
//	@Produce	json
//	@Param		X-Workspace-Id	header		int	true	"当前工作空间"
//	@Param		id				path		int	true	"任务 ID"
//	@Success	200				{object}	EvalTaskDTO
//	@Router		/api/admin/eval-tasks/{id} [get]
func (h *evalTaskHandler) get(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	v, err := h.tasks.Get(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toTaskViewDTO(v))
}

// start 启动任务
//
//	@Summary	启动评测任务
//	@Tags		admin-eval-task
//	@Produce	json
//	@Param		X-Workspace-Id	header		int	true	"当前工作空间"
//	@Param		id				path		int	true	"任务 ID"
//	@Success	200				{object}	EvalTaskDTO
//	@Failure	409				{object}	ErrorResponse
//	@Router		/api/admin/eval-tasks/{id}/start [post]
func (h *evalTaskHandler) start(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	v, err := h.tasks.Start(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toTaskViewDTO(v))
}

// cancel 取消任务
//
//	@Summary	取消评测任务
//	@Tags		admin-eval-task
//	@Produce	json
//	@Param		X-Workspace-Id	header		int	true	"当前工作空间"
//	@Param		id				path		int	true	"任务 ID"
//	@Success	200				{object}	EvalTaskDTO
//	@Failure	409				{object}	ErrorResponse
//	@Router		/api/admin/eval-tasks/{id}/cancel [post]
func (h *evalTaskHandler) cancel(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	v, err := h.tasks.Cancel(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toTaskViewDTO(v))
}

// remove 删除任务
//
//	@Summary	删除评测任务（物理删除回放结果）
//	@Tags		admin-eval-task
//	@Param		X-Workspace-Id	header	int	true	"当前工作空间"
//	@Param		id				path	int	true	"任务 ID"
//	@Success	204
//	@Failure	409	{object}	ErrorResponse
//	@Router		/api/admin/eval-tasks/{id} [delete]
func (h *evalTaskHandler) remove(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	if err := h.tasks.Delete(c.Request.Context(), id); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}

// getReport 对比报告
//
//	@Summary		评测对比报告
//	@Description	失败条目计入失败率，不计入质量分均值与延迟；通过率分母为该配置全部条目；质量分以人工分优先
//	@Tags			admin-eval-task
//	@Produce		json
//	@Param			X-Workspace-Id	header		int	true	"当前工作空间"
//	@Param			id				path		int	true	"任务 ID"
//	@Success		200				{object}	EvalReportDTO
//	@Router			/api/admin/eval-tasks/{id}/report [get]
func (h *evalTaskHandler) getReport(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	r, err := h.report.Report(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	out := EvalReportDTO{
		TaskID: r.Task.ID, Status: r.Task.Status, TotalCount: r.Task.TotalCount, DoneCount: r.Task.DoneCount,
		PassScore: r.Task.Config.PassScore, Configs: make([]EvalConfigReportDTO, 0, len(r.Configs)),
	}
	for _, cr := range r.Configs {
		out.Configs = append(out.Configs, EvalConfigReportDTO{
			CandidateID: cr.Candidate.ID, Kind: cr.Candidate.Kind, Name: cr.Candidate.Name,
			Total: cr.Stat.Total, Success: cr.Stat.Success, Failed: cr.Stat.Failed, AvgScore: cr.Stat.AvgScore,
			PassRate: cr.PassRate, FormatRate: cr.FormatRate, FailRate: cr.FailRate,
			AvgLatencyMs: cr.Stat.AvgLatencyMS, P95LatencyMs: cr.Stat.P95LatencyMS,
			PromptTokens: cr.Stat.PromptTokens, CompletionTokens: cr.Stat.CompletionTokens, JudgeTokens: cr.Stat.JudgeTokens,
			DiffAvgScore: cr.DiffAvgScore, DiffPassRate: cr.DiffPassRate, DiffFailRate: cr.DiffFailRate,
			DiffAvgLatencyMs: cr.DiffAvgLatencyMS, DiffTokens: cr.DiffTokens,
		})
	}
	c.JSON(200, out)
}

// results 逐条对比
//
//	@Summary	逐条样本对比
//	@Tags		admin-eval-task
//	@Produce	json
//	@Param		X-Workspace-Id	header		int		true	"当前工作空间"
//	@Param		id				path		int		true	"任务 ID"
//	@Param		filter			query		string	false	"worse_than_baseline / failed / reviewed"
//	@Param		page			query		int		false	"页码，默认 1"
//	@Param		pageSize		query		int		false	"每页条数，默认 20"
//	@Success	200				{object}	EvalComparePageDTO
//	@Router		/api/admin/eval-tasks/{id}/results [get]
func (h *evalTaskHandler) results(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	page, size := pageParams(c)
	rows, total, err := h.report.Compare(c.Request.Context(), id, c.Query("filter"), page, size)
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]EvalCompareRowDTO, 0, len(rows))
	for _, r := range rows {
		row := EvalCompareRowDTO{Item: toEvalItemDTO(&r.Item), Results: make([]EvalResultDTO, 0, len(r.Results))}
		for _, res := range r.Results {
			res := res
			row.Results = append(row.Results, toResultDTO(&res))
		}
		sortResults(row.Results)
		out = append(out, row)
	}
	c.JSON(200, EvalComparePageDTO{Total: total, Page: page, PageSize: size, Items: out})
}

func sortResults(rs []EvalResultDTO) {
	for i := 1; i < len(rs); i++ {
		for j := i; j > 0 && rs[j].CandidateID < rs[j-1].CandidateID; j-- {
			rs[j], rs[j-1] = rs[j-1], rs[j]
		}
	}
}

// score 人工评分
//
//	@Summary	人工评分（覆盖自动分）
//	@Description	score 为空表示撤销人工分，有效分回落到自动分；任务运行中也可评
//	@Tags		admin-eval-task
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int					true	"当前工作空间"
//	@Param		id				path		int					true	"任务 ID"
//	@Param		resultId		path		int					true	"结果 ID"
//	@Param		body			body		EvalScoreRequest	true	"评分"
//	@Success	200				{object}	EvalResultDTO
//	@Router		/api/admin/eval-tasks/{id}/results/{resultId}/score [put]
func (h *evalTaskHandler) score(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	rid, ok := subID(c, "resultId")
	if !ok {
		return
	}
	var req EvalScoreRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("请求体非法"))
		return
	}
	r, err := h.report.Score(c.Request.Context(), id, rid, req.Score, req.Note)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toResultDTO(r))
}

// publish 发布候选
//
//	@Summary		发布候选为 Scene 新版本
//	@Description	仅已完成的任务可发布；候选本身是已有版本时不重复创建，仅可设为生效
//	@Tags			admin-eval-task
//	@Accept			json
//	@Produce		json
//	@Param			X-Workspace-Id	header		int					true	"当前工作空间"
//	@Param			id				path		int					true	"任务 ID"
//	@Param			candidateId		path		int					true	"候选 ID"
//	@Param			body			body		EvalPublishRequest	false	"是否设为生效"
//	@Success		200				{object}	EvalPublishResponse
//	@Router			/api/admin/eval-tasks/{id}/candidates/{candidateId}/publish [post]
func (h *evalTaskHandler) publish(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	cid, ok := subID(c, "candidateId")
	if !ok {
		return
	}
	var req EvalPublishRequest
	_ = c.ShouldBindJSON(&req)
	r, err := h.report.Publish(c.Request.Context(), id, cid, req.Activate)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, EvalPublishResponse{VersionID: r.Version.ID, VersionNo: r.Version.VersionNo, Created: r.Created, Activated: r.Activated})
}
