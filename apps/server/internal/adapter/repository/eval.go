package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/usecase/port"
)

func numArg(v *float64) pgtype.Numeric {
	var n pgtype.Numeric
	if v == nil {
		return n
	}
	_ = n.Scan(strconv.FormatFloat(*v, 'f', 3, 64))
	return n
}

func numPtr(n pgtype.Numeric) *float64 {
	if !n.Valid {
		return nil
	}
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return nil
	}
	v := f.Float64
	return &v
}

func jsonOrNil(v any) []byte {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	return b
}

// ---------- 评测集 ----------

type evalDatasetRepository struct{ pool *pgxpool.Pool }

func NewEvalDatasetRepository(pool *pgxpool.Pool) port.EvalDatasetRepository {
	return &evalDatasetRepository{pool: pool}
}

func (r *evalDatasetRepository) List(ctx context.Context, sceneID *int64) ([]domain.EvalDataset, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.EvalDataset
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.ListEvalDatasets(ctx, sqlc.ListEvalDatasetsParams{WorkspaceID: ws, SceneID: int8Arg(sceneID)})
		if err != nil {
			return err
		}
		for _, x := range rows {
			out = append(out, domain.EvalDataset{
				ID: x.ID, WorkspaceID: x.WorkspaceID, SceneID: x.SceneID, SceneCode: x.SceneCode, Name: x.Name,
				Description: x.Description, ItemCount: x.ItemCount, CreatedBy: x.CreatedBy, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt,
			})
		}
		return nil
	})
	return out, mapErr(err)
}

func (r *evalDatasetRepository) Get(ctx context.Context, id int64) (*domain.EvalDataset, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out domain.EvalDataset
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		x, err := q.GetEvalDataset(ctx, sqlc.GetEvalDatasetParams{WorkspaceID: ws, ID: id})
		if err != nil {
			return err
		}
		out = domain.EvalDataset{
			ID: x.ID, WorkspaceID: x.WorkspaceID, SceneID: x.SceneID, SceneCode: x.SceneCode, Name: x.Name,
			Description: x.Description, ItemCount: x.ItemCount, CreatedBy: x.CreatedBy, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt,
		}
		return nil
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *evalDatasetRepository) Create(ctx context.Context, d *domain.EvalDataset) (*domain.EvalDataset, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var id int64
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		var err error
		id, err = q.CreateEvalDataset(ctx, sqlc.CreateEvalDatasetParams{
			WorkspaceID: ws, SceneID: d.SceneID, Name: d.Name, Description: d.Description, CreatedBy: d.CreatedBy,
		})
		if err != nil {
			return err
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionEvalDatasetCreate, TargetType: "eval_dataset", TargetID: idStr(id), TargetName: d.Name, WorkspaceID: ws,
			Summary: "创建评测集 " + d.Name, Detail: map[string]any{"sceneId": d.SceneID},
		})
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return r.Get(ctx, id)
}

func (r *evalDatasetRepository) Update(ctx context.Context, id int64, name, description string) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	return mapErr(withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		n, err := q.UpdateEvalDataset(ctx, sqlc.UpdateEvalDatasetParams{WorkspaceID: ws, ID: id, Name: name, Description: description})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionEvalDatasetUpdate, TargetType: "eval_dataset", TargetID: idStr(id), TargetName: name, WorkspaceID: ws,
			Summary: "更新评测集 " + name, Detail: map[string]any{"changedFields": []string{"name", "description"}, "description": description},
		})
	}))
}

func (r *evalDatasetRepository) Delete(ctx context.Context, id int64) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	return mapErr(withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		name := ""
		if d, err := q.GetEvalDataset(ctx, sqlc.GetEvalDatasetParams{WorkspaceID: ws, ID: id}); err == nil {
			name = d.Name
		}
		n, err := q.DeleteEvalDataset(ctx, sqlc.DeleteEvalDatasetParams{WorkspaceID: ws, ID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionEvalDatasetDelete, TargetType: "eval_dataset", TargetID: idStr(id), TargetName: name, WorkspaceID: ws,
			Summary: "删除评测集 " + name,
		})
	}))
}

func (r *evalDatasetRepository) CountActiveTasks(ctx context.Context, id int64) (int64, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return 0, err
	}
	var n int64
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		var err error
		n, err = q.CountEvalTasksByDataset(ctx, sqlc.CountEvalTasksByDatasetParams{WorkspaceID: ws, DatasetID: id})
		return err
	})
	return n, mapErr(err)
}

func (r *evalDatasetRepository) CountItems(ctx context.Context, datasetID int64) (int64, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return 0, err
	}
	var n int64
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		var err error
		n, err = q.CountEvalItems(ctx, sqlc.CountEvalItemsParams{WorkspaceID: ws, DatasetID: datasetID})
		return err
	})
	return n, mapErr(err)
}

func toEvalItem(x sqlc.EvalDatasetItem) domain.EvalItem {
	it := domain.EvalItem{
		ID: x.ID, WorkspaceID: x.WorkspaceID, DatasetID: x.DatasetID, Tags: x.Tags, InputHash: x.InputHash,
		SourceLogID: int8Ptr(x.SourceLogID), CreatedBy: x.CreatedBy, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt,
	}
	_ = json.Unmarshal(x.Input, &it.Input)
	if len(x.ExpectedOutput) > 0 {
		_ = json.Unmarshal(x.ExpectedOutput, &it.ExpectedOutput)
	}
	if it.Tags == nil {
		it.Tags = []string{}
	}
	return it
}

func (r *evalDatasetRepository) ListItems(ctx context.Context, datasetID int64, page, size int) ([]domain.EvalItem, int64, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, 0, err
	}
	var out []domain.EvalItem
	var total int64
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		var err error
		if total, err = q.CountEvalItems(ctx, sqlc.CountEvalItemsParams{WorkspaceID: ws, DatasetID: datasetID}); err != nil {
			return err
		}
		rows, err := q.ListEvalItems(ctx, sqlc.ListEvalItemsParams{WorkspaceID: ws, DatasetID: datasetID, Lim: int32(size), Off: int32((page - 1) * size)})
		if err != nil {
			return err
		}
		for _, x := range rows {
			out = append(out, toEvalItem(x))
		}
		return nil
	})
	return out, total, mapErr(err)
}

func (r *evalDatasetRepository) ListAllItems(ctx context.Context, datasetID int64, limit int) ([]domain.EvalItem, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.EvalItem
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.ListEvalItemsAll(ctx, sqlc.ListEvalItemsAllParams{WorkspaceID: ws, DatasetID: datasetID, Limit: int32(limit)})
		if err != nil {
			return err
		}
		for _, x := range rows {
			out = append(out, toEvalItem(x))
		}
		return nil
	})
	return out, mapErr(err)
}

func (r *evalDatasetRepository) GetItem(ctx context.Context, datasetID, itemID int64) (*domain.EvalItem, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out domain.EvalItem
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		x, err := q.GetEvalItem(ctx, sqlc.GetEvalItemParams{WorkspaceID: ws, DatasetID: datasetID, ID: itemID})
		if err != nil {
			return err
		}
		out = toEvalItem(x)
		return nil
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *evalDatasetRepository) GetItemsByIDs(ctx context.Context, ids []int64) ([]domain.EvalItem, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.EvalItem
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.GetEvalItemsByIDs(ctx, sqlc.GetEvalItemsByIDsParams{WorkspaceID: ws, Ids: ids})
		if err != nil {
			return err
		}
		for _, x := range rows {
			out = append(out, toEvalItem(x))
		}
		return nil
	})
	return out, mapErr(err)
}

func (r *evalDatasetRepository) AddItems(ctx context.Context, datasetID int64, items []domain.EvalItem) (int, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return 0, err
	}
	added := 0
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		for _, it := range items {
			in, _ := json.Marshal(it.Input)
			tags := it.Tags
			if tags == nil {
				tags = []string{}
			}
			var src pgtype.Int8
			if it.SourceLogID != nil {
				src = pgtype.Int8{Int64: *it.SourceLogID, Valid: true}
			}
			n, err := q.InsertEvalItem(ctx, sqlc.InsertEvalItemParams{
				WorkspaceID: ws, DatasetID: datasetID, Input: in, ExpectedOutput: jsonOrNil(it.ExpectedOutput), Tags: tags,
				InputHash: it.InputHash, SourceLogID: src, CreatedBy: it.CreatedBy,
			})
			if err != nil {
				return err
			}
			added += int(n)
		}
		// 一次调用只记一条汇总（导入也经此处），不逐条展开
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionEvalItemCreate, TargetType: "eval_dataset", TargetID: idStr(datasetID), WorkspaceID: ws,
			Summary: fmt.Sprintf("向评测集 #%d 添加样本（提交 %d 条，新增 %d 条）", datasetID, len(items), added),
			Detail:  map[string]any{"submitted": len(items), "added": added},
		})
	})
	if err != nil {
		return 0, mapErr(err)
	}
	return added, nil
}

func (r *evalDatasetRepository) UpdateItem(ctx context.Context, datasetID int64, it *domain.EvalItem) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	in, _ := json.Marshal(it.Input)
	tags := it.Tags
	if tags == nil {
		tags = []string{}
	}
	return mapErr(withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		n, err := q.UpdateEvalItem(ctx, sqlc.UpdateEvalItemParams{
			WorkspaceID: ws, DatasetID: datasetID, ID: it.ID, Input: in, ExpectedOutput: jsonOrNil(it.ExpectedOutput), Tags: tags, InputHash: it.InputHash,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionEvalItemUpdate, TargetType: "eval_dataset_item", TargetID: idStr(it.ID), WorkspaceID: ws,
			Summary: fmt.Sprintf("更新评测集 #%d 的样本 #%d", datasetID, it.ID), Detail: map[string]any{"datasetId": datasetID},
		})
	}))
}

func (r *evalDatasetRepository) DeleteItem(ctx context.Context, datasetID, itemID int64) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	return mapErr(withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		n, err := q.DeleteEvalItem(ctx, sqlc.DeleteEvalItemParams{WorkspaceID: ws, DatasetID: datasetID, ID: itemID})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionEvalItemDelete, TargetType: "eval_dataset_item", TargetID: idStr(itemID), WorkspaceID: ws,
			Summary: fmt.Sprintf("删除评测集 #%d 的样本 #%d", datasetID, itemID), Detail: map[string]any{"datasetId": datasetID},
		})
	}))
}

// ---------- 评测任务 ----------

type evalTaskRepository struct{ pool *pgxpool.Pool }

func NewEvalTaskRepository(pool *pgxpool.Pool) port.EvalTaskRepository {
	return &evalTaskRepository{pool: pool}
}

func toEvalTask(x sqlc.EvalTask) domain.EvalTask {
	t := domain.EvalTask{
		ID: x.ID, WorkspaceID: x.WorkspaceID, DatasetID: x.DatasetID, Name: x.Name, Status: x.Status,
		TotalCount: x.TotalCount, DoneCount: x.DoneCount, ErrorMsg: x.ErrorMsg, StartedAt: tsPtr(x.StartedAt),
		FinishedAt: tsPtr(x.FinishedAt), CreatedBy: x.CreatedBy, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt,
	}
	if x.SceneID.Valid {
		t.SceneID = x.SceneID.Int64
	}
	_ = json.Unmarshal(x.Config, &t.Config)
	return t
}

func toEvalCandidate(x sqlc.EvalCandidate) domain.EvalCandidate {
	c := domain.EvalCandidate{
		ID: x.ID, WorkspaceID: x.WorkspaceID, TaskID: x.TaskID, Kind: x.Kind, Name: x.Name, SortNo: x.SortNo,
		SceneVersionID: int8Ptr(x.SceneVersionID), PublishedVersionID: int8Ptr(x.PublishedVersionID),
	}
	_ = json.Unmarshal(x.Config, &c.Config)
	return c
}

func (r *evalTaskRepository) Create(ctx context.Context, t *domain.EvalTask, cands []domain.EvalCandidate) (*domain.EvalTask, []domain.EvalCandidate, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, nil, err
	}
	cfg, _ := json.Marshal(t.Config)
	var out domain.EvalTask
	var outC []domain.EvalCandidate
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.CreateEvalTask(ctx, sqlc.CreateEvalTaskParams{
			WorkspaceID: ws, DatasetID: t.DatasetID, SceneID: pgtype.Int8{Int64: t.SceneID, Valid: true},
			Name: t.Name, TotalCount: t.TotalCount, Config: cfg, CreatedBy: t.CreatedBy,
		})
		if err != nil {
			return err
		}
		out = toEvalTask(row)
		for i, c := range cands {
			cc, _ := json.Marshal(c.Config)
			var ver pgtype.Int8
			if c.SceneVersionID != nil {
				ver = pgtype.Int8{Int64: *c.SceneVersionID, Valid: true}
			}
			cr, err := q.CreateEvalCandidate(ctx, sqlc.CreateEvalCandidateParams{
				WorkspaceID: ws, TaskID: row.ID, Kind: c.Kind, Name: c.Name, SortNo: int32(i), SceneVersionID: ver, Config: cc, CreatedBy: t.CreatedBy,
			})
			if err != nil {
				return err
			}
			outC = append(outC, toEvalCandidate(cr))
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionEvalTaskCreate, TargetType: "eval_task", TargetID: idStr(row.ID), TargetName: t.Name, WorkspaceID: ws,
			Summary: "创建评测任务 " + t.Name, Detail: map[string]any{"datasetId": t.DatasetID, "sceneId": t.SceneID, "candidates": len(cands)},
		})
	})
	if err != nil {
		return nil, nil, mapErr(err)
	}
	return &out, outC, nil
}

func (r *evalTaskRepository) Get(ctx context.Context, id int64) (*domain.EvalTask, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out domain.EvalTask
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.GetEvalTask(ctx, sqlc.GetEvalTaskParams{WorkspaceID: ws, ID: id})
		if err != nil {
			return err
		}
		out = toEvalTask(row)
		return nil
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *evalTaskRepository) List(ctx context.Context, datasetID *int64, page, size int) ([]port.EvalTaskListItem, int64, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, 0, err
	}
	var out []port.EvalTaskListItem
	var total int64
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		var err error
		if total, err = q.CountEvalTasks(ctx, sqlc.CountEvalTasksParams{WorkspaceID: ws, DatasetID: int8Arg(datasetID)}); err != nil {
			return err
		}
		rows, err := q.ListEvalTasks(ctx, sqlc.ListEvalTasksParams{WorkspaceID: ws, DatasetID: int8Arg(datasetID), Lim: int32(size), Off: int32((page - 1) * size)})
		if err != nil {
			return err
		}
		for _, x := range rows {
			t := toEvalTask(sqlc.EvalTask{
				ID: x.ID, WorkspaceID: x.WorkspaceID, DatasetID: x.DatasetID, Name: x.Name, Status: x.Status, TotalCount: x.TotalCount,
				DoneCount: x.DoneCount, Config: x.Config, ErrorMsg: x.ErrorMsg, CreatedBy: x.CreatedBy, CreatedAt: x.CreatedAt,
				UpdatedAt: x.UpdatedAt, SceneID: x.SceneID, StartedAt: x.StartedAt, FinishedAt: x.FinishedAt,
			})
			out = append(out, port.EvalTaskListItem{EvalTask: t, DatasetName: x.DatasetName, SceneCode: x.SceneCode})
		}
		return nil
	})
	return out, total, mapErr(err)
}

func (r *evalTaskRepository) Candidates(ctx context.Context, taskID int64) ([]domain.EvalCandidate, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.EvalCandidate
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.ListEvalCandidates(ctx, sqlc.ListEvalCandidatesParams{WorkspaceID: ws, TaskID: taskID})
		if err != nil {
			return err
		}
		for _, x := range rows {
			out = append(out, toEvalCandidate(x))
		}
		return nil
	})
	return out, mapErr(err)
}

func (r *evalTaskRepository) Candidate(ctx context.Context, taskID, id int64) (*domain.EvalCandidate, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out domain.EvalCandidate
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		x, err := q.GetEvalCandidate(ctx, sqlc.GetEvalCandidateParams{WorkspaceID: ws, TaskID: taskID, ID: id})
		if err != nil {
			return err
		}
		out = toEvalCandidate(x)
		return nil
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *evalTaskRepository) Start(ctx context.Context, id int64) (bool, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return false, err
	}
	var n int64
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		var err error
		n, err = q.StartEvalTask(ctx, sqlc.StartEvalTaskParams{WorkspaceID: ws, ID: id})
		if err != nil {
			return err
		}
		return auditAffected(ctx, q, n, audit.Entry{
			Action: audit.ActionEvalTaskStart, TargetType: "eval_task", TargetID: idStr(id), WorkspaceID: ws, Summary: fmt.Sprintf("启动评测任务 #%d", id),
		})
	})
	return n > 0, mapErr(err)
}

func (r *evalTaskRepository) Cancel(ctx context.Context, id int64) (bool, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return false, err
	}
	var n int64
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		var err error
		n, err = q.CancelEvalTask(ctx, sqlc.CancelEvalTaskParams{WorkspaceID: ws, ID: id})
		if err != nil {
			return err
		}
		return auditAffected(ctx, q, n, audit.Entry{
			Action: audit.ActionEvalTaskCancel, TargetType: "eval_task", TargetID: idStr(id), WorkspaceID: ws, Summary: fmt.Sprintf("取消评测任务 #%d", id),
		})
	})
	return n > 0, mapErr(err)
}

func (r *evalTaskRepository) Delete(ctx context.Context, id int64) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	return mapErr(withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		if err := q.DeleteEvalResultsByTask(ctx, sqlc.DeleteEvalResultsByTaskParams{WorkspaceID: ws, TaskID: id}); err != nil {
			return err
		}
		if err := q.SoftDeleteEvalCandidates(ctx, sqlc.SoftDeleteEvalCandidatesParams{WorkspaceID: ws, TaskID: id}); err != nil {
			return err
		}
		name := ""
		if t, err := q.GetEvalTask(ctx, sqlc.GetEvalTaskParams{WorkspaceID: ws, ID: id}); err == nil {
			name = t.Name
		}
		n, err := q.SoftDeleteEvalTask(ctx, sqlc.SoftDeleteEvalTaskParams{WorkspaceID: ws, ID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionEvalTaskDelete, TargetType: "eval_task", TargetID: idStr(id), TargetName: name, WorkspaceID: ws,
			Summary: "删除评测任务 " + name,
		})
	}))
}

func (r *evalTaskRepository) SetCandidatePublished(ctx context.Context, taskID, candidateID, versionID int64) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	return mapErr(withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		n, err := q.SetEvalCandidatePublished(ctx, sqlc.SetEvalCandidatePublishedParams{
			WorkspaceID: ws, TaskID: taskID, ID: candidateID, PublishedVersionID: pgtype.Int8{Int64: versionID, Valid: true},
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionEvalCandidatePublish, TargetType: "eval_candidate", TargetID: idStr(candidateID), WorkspaceID: ws,
			Summary: fmt.Sprintf("发布评测任务 #%d 的候选 #%d 为场景版本 #%d", taskID, candidateID, versionID),
			Detail:  map[string]any{"taskId": taskID, "versionId": versionID},
		})
	}))
}

func (r *evalTaskRepository) VersionReferenced(ctx context.Context, versionID int64) (bool, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return false, err
	}
	var n int64
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		var err error
		n, err = q.CountEvalCandidatesByVersion(ctx, sqlc.CountEvalCandidatesByVersionParams{WorkspaceID: ws, SceneVersionID: pgtype.Int8{Int64: versionID, Valid: true}})
		return err
	})
	return n > 0, mapErr(err)
}

// ---------- 租约 ----------

type evalLeaseRepository struct{ pool *pgxpool.Pool }

func NewEvalLeaseRepository(pool *pgxpool.Pool) port.EvalLeaseRepository {
	return &evalLeaseRepository{pool: pool}
}

func (r *evalLeaseRepository) Claim(ctx context.Context, instance string, staleSecs, limit int) ([]domain.EvalTask, error) {
	var out []domain.EvalTask
	err := withBypass(ctx, r.pool, func(q *sqlc.Queries) error {
		rows, err := q.ClaimEvalTasks(ctx, sqlc.ClaimEvalTasksParams{Instance: instance, StaleSecs: int32(staleSecs), Lim: int32(limit)})
		if err != nil {
			return err
		}
		for _, x := range rows {
			out = append(out, toEvalTask(x))
		}
		return nil
	})
	return out, err
}

func (r *evalLeaseRepository) Heartbeat(ctx context.Context, taskID int64, instance string) (string, bool, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return "", false, err
	}
	var status string
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		var err error
		status, err = q.HeartbeatEvalTask(ctx, sqlc.HeartbeatEvalTaskParams{WorkspaceID: ws, ID: taskID, LockedBy: pgtype.Text{String: instance, Valid: true}})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return status, err == nil, err
}

func (r *evalLeaseRepository) SyncProgress(ctx context.Context, taskID int64) (int32, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return 0, err
	}
	var n int32
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		var err error
		n, err = q.SyncEvalProgress(ctx, sqlc.SyncEvalProgressParams{WorkspaceID: ws, ID: taskID})
		return err
	})
	return n, err
}

func (r *evalLeaseRepository) Finish(ctx context.Context, taskID int64, instance, status, errMsg string) (bool, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return false, err
	}
	var n int64
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		var err error
		n, err = q.FinishEvalTask(ctx, sqlc.FinishEvalTaskParams{WorkspaceID: ws, ID: taskID, LockedBy: instance, Status: status, ErrorMsg: errMsg})
		return err
	})
	return n > 0, err
}

// ---------- 结果 ----------

type evalResultRepository struct{ pool *pgxpool.Pool }

func NewEvalResultRepository(pool *pgxpool.Pool) port.EvalResultRepository {
	return &evalResultRepository{pool: pool}
}

func toEvalResult(x sqlc.EvalRunResult) domain.EvalResult {
	r := domain.EvalResult{
		ID: x.ID, WorkspaceID: x.WorkspaceID, TaskID: x.TaskID, CandidateID: x.CandidateID, ItemID: x.ItemID,
		Score: numPtr(x.Score), AutoScore: numPtr(x.AutoScore), ManualScore: numPtr(x.ManualScore), ManualBy: x.ManualBy.String,
		ManualAt: tsPtr(x.ManualAt), ManualNote: x.ManualNote, ReusedLogID: int8Ptr(x.ReusedLogID),
		PromptTokens: x.PromptTokens, CompletionTokens: x.CompletionTokens, JudgePromptTok: x.JudgePromptTokens,
		JudgeCompleteTok: x.JudgeCompletionTokens, LatencyMS: x.LatencyMs, Status: x.Status, ErrorMsg: x.ErrorMsg,
		CreatedBy: x.CreatedBy, CreatedAt: x.CreatedAt,
	}
	if x.FormatOk.Valid {
		v := x.FormatOk.Bool
		r.FormatOK = &v
	}
	var o struct {
		Content string `json:"content"`
	}
	_ = json.Unmarshal(x.Output, &o)
	r.Output = o.Content
	_ = json.Unmarshal(x.ScoreDetail, &r.Detail)
	return r
}

func (r *evalResultRepository) Insert(ctx context.Context, e *domain.EvalResult) (bool, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return false, err
	}
	out, _ := json.Marshal(map[string]any{"content": e.Output})
	det, _ := json.Marshal(e.Detail)
	var fmtOK pgtype.Bool
	if e.FormatOK != nil {
		fmtOK = pgtype.Bool{Bool: *e.FormatOK, Valid: true}
	}
	var reused pgtype.Int8
	if e.ReusedLogID != nil {
		reused = pgtype.Int8{Int64: *e.ReusedLogID, Valid: true}
	}
	var n int64
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		// 任务已取消/删除则丢弃，与取消、删除互斥
		if _, err := q.LockRunningEvalTask(ctx, sqlc.LockRunningEvalTaskParams{WorkspaceID: ws, ID: e.TaskID}); err != nil {
			return err
		}
		var err error
		n, err = q.InsertEvalResult(ctx, sqlc.InsertEvalResultParams{
			WorkspaceID: ws, TaskID: e.TaskID, CandidateID: e.CandidateID, ItemID: e.ItemID, Output: out,
			Score: numArg(e.Score), AutoScore: numArg(e.AutoScore), ScoreDetail: det,
			PromptTokens: e.PromptTokens, CompletionTokens: e.CompletionTokens,
			JudgePromptTokens: e.JudgePromptTok, JudgeCompletionTokens: e.JudgeCompleteTok,
			LatencyMs: e.LatencyMS, Status: e.Status, ErrorMsg: e.ErrorMsg, FormatOk: fmtOK, ReusedLogID: reused, CreatedBy: e.CreatedBy,
		})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return n > 0, mapErr(err)
}

func (r *evalResultRepository) DoneUnits(ctx context.Context, taskID int64) (map[[2]int64]bool, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	out := map[[2]int64]bool{}
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.ListEvalDoneUnits(ctx, sqlc.ListEvalDoneUnitsParams{WorkspaceID: ws, TaskID: taskID})
		if err != nil {
			return err
		}
		for _, x := range rows {
			out[[2]int64{x.CandidateID, x.ItemID}] = true
		}
		return nil
	})
	return out, mapErr(err)
}

func (r *evalResultRepository) Get(ctx context.Context, taskID, id int64) (*domain.EvalResult, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out domain.EvalResult
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		x, err := q.GetEvalResult(ctx, sqlc.GetEvalResultParams{WorkspaceID: ws, TaskID: taskID, ID: id})
		if err != nil {
			return err
		}
		out = toEvalResult(x)
		return nil
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *evalResultRepository) SetManual(ctx context.Context, taskID, id int64, score *float64, by, note string) (*domain.EvalResult, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out domain.EvalResult
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		x, err := q.SetEvalManualScore(ctx, sqlc.SetEvalManualScoreParams{
			WorkspaceID: ws, TaskID: taskID, ID: id, Manual: numArg(score), By: by, Note: note,
		})
		if err != nil {
			return err
		}
		out = toEvalResult(x)
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionEvalResultSetScore, TargetType: "eval_result", TargetID: idStr(id), WorkspaceID: ws,
			Summary: fmt.Sprintf("人工评分：评测任务 #%d 的结果 #%d", taskID, id), Detail: map[string]any{"taskId": taskID, "score": score, "note": note},
		})
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *evalResultRepository) Aggregate(ctx context.Context, taskID int64, passScore float64) ([]domain.CandidateStat, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.CandidateStat
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.AggregateEvalResults(ctx, sqlc.AggregateEvalResultsParams{WorkspaceID: ws, TaskID: taskID, PassScore: numArg(&passScore)})
		if err != nil {
			return err
		}
		for _, x := range rows {
			s := domain.CandidateStat{
				CandidateID: x.CandidateID, Total: x.Total, Success: x.Success, Failed: x.Failed, Passed: x.Passed,
				FormatKnown: x.FormatKnown, FormatOK: x.FormatOkCnt, AvgLatencyMS: x.AvgLatency, P95LatencyMS: x.P95Latency,
				PromptTokens: x.PromptTokens, CompletionTokens: x.CompletionTokens, JudgeTokens: x.JudgeTokens,
			}
			if x.Scored > 0 {
				v := x.AvgScore
				s.AvgScore = &v
			}
			out = append(out, s)
		}
		return nil
	})
	return out, mapErr(err)
}

func (r *evalResultRepository) CompareItems(ctx context.Context, taskID int64, filter string, page, size int) ([]int64, int64, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, 0, err
	}
	var ids []int64
	var total int64
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.ListEvalCompareItems(ctx, sqlc.ListEvalCompareItemsParams{
			WorkspaceID: ws, TaskID: taskID, Filter: filter, Lim: int32(size), Off: int32((page - 1) * size),
		})
		if err != nil {
			return err
		}
		for _, x := range rows {
			ids = append(ids, x.ItemID)
			total = x.Total
		}
		return nil
	})
	return ids, total, mapErr(err)
}

func (r *evalResultRepository) ByItems(ctx context.Context, taskID int64, itemIDs []int64) ([]domain.EvalResult, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.EvalResult
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.ListEvalResultsByItems(ctx, sqlc.ListEvalResultsByItemsParams{WorkspaceID: ws, TaskID: taskID, ItemIds: itemIDs})
		if err != nil {
			return err
		}
		for _, x := range rows {
			out = append(out, toEvalResult(x))
		}
		return nil
	})
	return out, mapErr(err)
}

// ---------- 日志只读源 ----------

type evalLogSource struct{ pool *pgxpool.Pool }

func NewEvalLogSource(pool *pgxpool.Pool) port.EvalLogSource { return &evalLogSource{pool: pool} }

func (r *evalLogSource) Count(ctx context.Context, f port.EvalLogFilter) (int64, error) {
	var n int64
	err := withWorkspace(ctx, r.pool, f.WorkspaceID, func(q *sqlc.Queries) error {
		var err error
		n, err = q.CountCallLogsForDataset(ctx, sqlc.CountCallLogsForDatasetParams{
			WorkspaceID: f.WorkspaceID, SceneID: f.SceneID, FromTs: f.From, ToTs: f.To,
			VersionID: int8Arg(f.VersionID), ModelID: int8Arg(f.ModelID), Status: textArg(f.Status),
			ApiKeyID: int8Arg(f.APIKeyID), TraceID: textArg(f.TraceID), BizID: textArg(f.BizID),
		})
		return err
	})
	return n, mapErr(err)
}

func decodeVars(b []byte) map[string]any {
	var m map[string]any
	if json.Unmarshal(b, &m) != nil || m == nil {
		return map[string]any{}
	}
	return m
}

func (r *evalLogSource) ListInputs(ctx context.Context, f port.EvalLogFilter, limit int) ([]port.LogInput, error) {
	var out []port.LogInput
	err := withWorkspace(ctx, r.pool, f.WorkspaceID, func(q *sqlc.Queries) error {
		rows, err := q.ListCallLogInputs(ctx, sqlc.ListCallLogInputsParams{
			WorkspaceID: f.WorkspaceID, SceneID: f.SceneID, FromTs: f.From, ToTs: f.To,
			VersionID: int8Arg(f.VersionID), ModelID: int8Arg(f.ModelID), Status: textArg(f.Status), Lim: int32(limit),
			ApiKeyID: int8Arg(f.APIKeyID), TraceID: textArg(f.TraceID), BizID: textArg(f.BizID),
		})
		if err != nil {
			return err
		}
		for _, x := range rows {
			out = append(out, port.LogInput{ID: x.ID, SceneID: f.SceneID, Variables: decodeVars(x.Variables)})
		}
		return nil
	})
	return out, mapErr(err)
}

func (r *evalLogSource) InputsByIDs(ctx context.Context, workspaceID int64, ids []int64) ([]port.LogInput, error) {
	var out []port.LogInput
	err := withWorkspace(ctx, r.pool, workspaceID, func(q *sqlc.Queries) error {
		rows, err := q.GetCallLogInputsByIDs(ctx, sqlc.GetCallLogInputsByIDsParams{WorkspaceID: workspaceID, Ids: ids})
		if err != nil {
			return err
		}
		for _, x := range rows {
			out = append(out, port.LogInput{ID: x.ID, SceneID: x.SceneID, Source: x.Source, Variables: decodeVars(x.Variables)})
		}
		return nil
	})
	return out, mapErr(err)
}

func (r *evalLogSource) ReuseInfo(ctx context.Context, workspaceID int64, ids []int64) ([]port.LogReuse, error) {
	var out []port.LogReuse
	err := withWorkspace(ctx, r.pool, workspaceID, func(q *sqlc.Queries) error {
		rows, err := q.GetCallLogsForReuse(ctx, sqlc.GetCallLogsForReuseParams{WorkspaceID: workspaceID, Ids: ids})
		if err != nil {
			return err
		}
		for _, x := range rows {
			out = append(out, port.LogReuse{
				ID: x.ID, VersionID: x.SceneVersionID, Status: x.Status, Content: x.Content,
				PromptTokens: x.PromptTokens, CompletionTokens: x.CompletionTokens, LatencyMS: x.LatencyMs,
			})
		}
		return nil
	})
	return out, mapErr(err)
}
