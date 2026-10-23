// Package eval 评测用例：评测集、评测任务、回放与评分。
package eval

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

func mapErr(err error, notFound, conflict string) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrNotFound):
		return apperr.NotFound(notFound)
	case errors.Is(err, domain.ErrConflict):
		return apperr.Conflict(conflict)
	}
	return apperr.Internal(err)
}

// DatasetUsecase 评测集与条目管理（工作空间取自 ctx）。
type DatasetUsecase struct {
	repo     port.EvalDatasetRepository
	scenes   port.SceneRepository
	logs     port.EvalLogSource
	maxItems int
	now      func() time.Time
}

func NewDatasetUsecase(repo port.EvalDatasetRepository, scenes port.SceneRepository, logs port.EvalLogSource, maxItems int) *DatasetUsecase {
	return &DatasetUsecase{repo: repo, scenes: scenes, logs: logs, maxItems: maxItems, now: time.Now}
}

func validName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if n := utf8.RuneCountInString(s); n == 0 || n > 100 {
		return "", apperr.BadRequest("名称长度需在 1~100 个字符之间")
	}
	return s, nil
}

func (u *DatasetUsecase) List(ctx context.Context, sceneID *int64) ([]domain.EvalDataset, error) {
	out, err := u.repo.List(ctx, sceneID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return out, nil
}

func (u *DatasetUsecase) Get(ctx context.Context, id int64) (*domain.EvalDataset, error) {
	d, err := u.repo.Get(ctx, id)
	return d, mapErr(err, "评测集不存在", "")
}

func (u *DatasetUsecase) Create(ctx context.Context, sceneID int64, name, description string) (*domain.EvalDataset, error) {
	name, err := validName(name)
	if err != nil {
		return nil, err
	}
	if _, err := u.scenes.Get(ctx, sceneID); err != nil {
		return nil, mapErr(err, "Scene 不存在", "")
	}
	d, err := u.repo.Create(ctx, &domain.EvalDataset{SceneID: sceneID, Name: name, Description: description, CreatedBy: reqctx.Operator(ctx)})
	return d, mapErr(err, "", "同名评测集已存在")
}

func (u *DatasetUsecase) Update(ctx context.Context, id int64, name, description string) (*domain.EvalDataset, error) {
	name, err := validName(name)
	if err != nil {
		return nil, err
	}
	if err := u.repo.Update(ctx, id, name, description); err != nil {
		return nil, mapErr(err, "评测集不存在", "同名评测集已存在")
	}
	return u.Get(ctx, id)
}

func (u *DatasetUsecase) Delete(ctx context.Context, id int64) error {
	if _, err := u.Get(ctx, id); err != nil {
		return err
	}
	n, err := u.repo.CountActiveTasks(ctx, id)
	if err != nil {
		return apperr.Internal(err)
	}
	if n > 0 {
		return apperr.Conflict("评测集被未结束的评测任务引用，请先取消任务")
	}
	return mapErr(u.repo.Delete(ctx, id), "评测集不存在", "")
}

// sceneVariableDefs 取 Scene 用于校验条目的变量定义：优先生效版本，其次最新版本；都没有则为空。
func (u *DatasetUsecase) sceneVariableDefs(ctx context.Context, sceneID int64) ([]domain.VariableDef, error) {
	s, err := u.scenes.Get(ctx, sceneID)
	if err != nil {
		return nil, mapErr(err, "Scene 不存在", "")
	}
	if s.ActiveVersionID != nil {
		v, err := u.scenes.GetVersion(ctx, sceneID, *s.ActiveVersionID)
		if err != nil {
			return nil, mapErr(err, "生效版本不存在", "")
		}
		return v.Variables, nil
	}
	vs, err := u.scenes.ListVersions(ctx, sceneID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if len(vs) > 0 {
		return vs[0].Variables, nil
	}
	return nil, nil
}

// missingRequired 返回缺失的必填变量（Required 且无默认值）。
func missingRequired(defs []domain.VariableDef, in map[string]any) []string {
	var miss []string
	for _, d := range defs {
		if !d.Required || d.Default != nil {
			continue
		}
		v, ok := in[d.Name]
		if !ok || v == nil || fmt.Sprint(v) == "" {
			miss = append(miss, d.Name)
		}
	}
	return miss
}

func (u *DatasetUsecase) checkCapacity(ctx context.Context, datasetID int64, adding int) error {
	n, err := u.repo.CountItems(ctx, datasetID)
	if err != nil {
		return apperr.Internal(err)
	}
	if int(n)+adding > u.maxItems {
		return apperr.BadRequest(fmt.Sprintf("评测集条目数不能超过 %d（当前 %d，本次新增 %d）", u.maxItems, n, adding))
	}
	return nil
}

// ItemInput 手动新增/修改条目的入参。
type ItemInput struct {
	Input          map[string]any
	ExpectedOutput any
	Tags           []string
}

// AddResult 新增结果。
type AddResult struct {
	Added     int  `json:"added"`
	Skipped   int  `json:"skipped"`             // 因输入重复被跳过
	Matched   int  `json:"matched,omitempty"`   // 从日志创建时匹配到的总数
	Truncated bool `json:"truncated,omitempty"` // 匹配数超过上限被截断
}

func newItem(in ItemInput, by string, src *int64) domain.EvalItem {
	return domain.EvalItem{
		Input: in.Input, ExpectedOutput: in.ExpectedOutput, Tags: cleanTags(in.Tags),
		InputHash: domain.InputHash(in.Input), SourceLogID: src, CreatedBy: by,
	}
}

func cleanTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func (u *DatasetUsecase) ListItems(ctx context.Context, datasetID int64, page, size int) ([]domain.EvalItem, int64, error) {
	if _, err := u.Get(ctx, datasetID); err != nil {
		return nil, 0, err
	}
	items, total, err := u.repo.ListItems(ctx, datasetID, page, size)
	if err != nil {
		return nil, 0, apperr.Internal(err)
	}
	return items, total, nil
}

func (u *DatasetUsecase) AddItem(ctx context.Context, datasetID int64, in ItemInput) (*AddResult, error) {
	d, err := u.Get(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	if len(in.Input) == 0 {
		return nil, apperr.BadRequest("input 不能为空")
	}
	defs, err := u.sceneVariableDefs(ctx, d.SceneID)
	if err != nil {
		return nil, err
	}
	if miss := missingRequired(defs, in.Input); len(miss) > 0 {
		return nil, apperr.BadRequest("缺少必填变量：" + strings.Join(miss, "、"))
	}
	if err := u.checkCapacity(ctx, datasetID, 1); err != nil {
		return nil, err
	}
	added, err := u.repo.AddItems(ctx, datasetID, []domain.EvalItem{newItem(in, reqctx.Operator(ctx), nil)})
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return &AddResult{Added: added, Skipped: 1 - added}, nil
}

func (u *DatasetUsecase) UpdateItem(ctx context.Context, datasetID, itemID int64, in ItemInput) (*domain.EvalItem, error) {
	d, err := u.Get(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	if _, err := u.repo.GetItem(ctx, datasetID, itemID); err != nil {
		return nil, mapErr(err, "条目不存在", "")
	}
	if len(in.Input) == 0 {
		return nil, apperr.BadRequest("input 不能为空")
	}
	defs, err := u.sceneVariableDefs(ctx, d.SceneID)
	if err != nil {
		return nil, err
	}
	if miss := missingRequired(defs, in.Input); len(miss) > 0 {
		return nil, apperr.BadRequest("缺少必填变量：" + strings.Join(miss, "、"))
	}
	it := newItem(in, "", nil)
	it.ID = itemID
	if err := u.repo.UpdateItem(ctx, datasetID, &it); err != nil {
		return nil, mapErr(err, "条目不存在", "与评测集中已有条目的输入重复")
	}
	out, err := u.repo.GetItem(ctx, datasetID, itemID)
	return out, mapErr(err, "条目不存在", "")
}

func (u *DatasetUsecase) DeleteItem(ctx context.Context, datasetID, itemID int64) error {
	if _, err := u.Get(ctx, datasetID); err != nil {
		return err
	}
	return mapErr(u.repo.DeleteItem(ctx, datasetID, itemID), "条目不存在", "")
}

// LogFilter 从调用日志创建条目的筛选条件。范围固定为当前工作空间与评测集所绑 Scene。
type LogFilter struct {
	From, To  time.Time
	VersionID *int64
	ModelID   *int64
	Status    string
	APIKeyID  *int64
	TraceID   string
	BizID     string
	Limit     int
}

func (u *DatasetUsecase) logFilter(ctx context.Context, d *domain.EvalDataset, f LogFilter) (port.EvalLogFilter, error) {
	ws, ok := reqctx.WorkspaceID(ctx)
	if !ok {
		return port.EvalLogFilter{}, apperr.BadRequest("缺少工作空间")
	}
	if f.To.IsZero() {
		f.To = u.now().Add(time.Minute)
	}
	if f.From.IsZero() {
		f.From = f.To.AddDate(0, 0, -30)
	}
	if !f.From.Before(f.To) {
		return port.EvalLogFilter{}, apperr.BadRequest("开始时间必须早于结束时间")
	}
	return port.EvalLogFilter{WorkspaceID: ws, SceneID: d.SceneID, From: f.From, To: f.To, VersionID: f.VersionID, ModelID: f.ModelID, Status: f.Status,
		APIKeyID: f.APIKeyID, TraceID: f.TraceID, BizID: f.BizID}, nil
}

// PreviewFromLogs 预览匹配数量，不创建条目。
func (u *DatasetUsecase) PreviewFromLogs(ctx context.Context, datasetID int64, f LogFilter) (int64, error) {
	d, err := u.Get(ctx, datasetID)
	if err != nil {
		return 0, err
	}
	lf, err := u.logFilter(ctx, d, f)
	if err != nil {
		return 0, err
	}
	n, err := u.logs.Count(ctx, lf)
	if err != nil {
		return 0, apperr.Internal(err)
	}
	return n, nil
}

// CreateFromLogs 复制匹配日志的输入变量为条目；超过上限只取最新的前 N 条。
func (u *DatasetUsecase) CreateFromLogs(ctx context.Context, datasetID int64, f LogFilter) (*AddResult, error) {
	d, err := u.Get(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	lf, err := u.logFilter(ctx, d, f)
	if err != nil {
		return nil, err
	}
	matched, err := u.logs.Count(ctx, lf)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	n, err := u.repo.CountItems(ctx, datasetID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	remain := u.maxItems - int(n)
	if remain <= 0 {
		return nil, apperr.BadRequest(fmt.Sprintf("评测集条目数已达上限 %d", u.maxItems))
	}
	limit := f.Limit
	if limit <= 0 || limit > remain {
		limit = remain
	}
	inputs, err := u.logs.ListInputs(ctx, lf, limit)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	res, err := u.addFromLogs(ctx, datasetID, inputs)
	if err != nil {
		return nil, err
	}
	res.Matched = int(matched)
	res.Truncated = int(matched) > len(inputs)
	return res, nil
}

// AddFromLogIDs 将指定日志（如日志详情页一键加入）的输入复制为条目；日志须属于评测集所绑 Scene。
func (u *DatasetUsecase) AddFromLogIDs(ctx context.Context, datasetID int64, ids []int64) (*AddResult, error) {
	d, err := u.Get(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, apperr.BadRequest("logIds 不能为空")
	}
	ws, _ := reqctx.WorkspaceID(ctx)
	inputs, err := u.logs.InputsByIDs(ctx, ws, ids)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if len(inputs) == 0 {
		return nil, apperr.NotFound("日志不存在或已被清理")
	}
	for _, in := range inputs {
		if in.Source == domain.SourcePlayground {
			return nil, apperr.BadRequest("测试调用不可加入评测集")
		}
		if in.SceneID != d.SceneID {
			return nil, apperr.BadRequest("日志所属 Scene 与评测集绑定的 Scene 不一致")
		}
	}
	if err := u.checkCapacity(ctx, datasetID, len(inputs)); err != nil {
		return nil, err
	}
	return u.addFromLogs(ctx, datasetID, inputs)
}

func (u *DatasetUsecase) addFromLogs(ctx context.Context, datasetID int64, inputs []port.LogInput) (*AddResult, error) {
	by := reqctx.Operator(ctx)
	items := make([]domain.EvalItem, 0, len(inputs))
	for _, in := range inputs {
		id := in.ID
		items = append(items, newItem(ItemInput{Input: in.Variables}, by, &id))
	}
	added, err := u.repo.AddItems(ctx, datasetID, items)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return &AddResult{Added: added, Skipped: len(items) - added}, nil
}
