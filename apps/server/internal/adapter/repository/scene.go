package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

type sceneRepository struct{ pool *pgxpool.Pool }

func NewSceneRepository(pool *pgxpool.Pool) port.SceneRepository {
	return &sceneRepository{pool: pool}
}

// ErrNoWorkspace 上下文中缺少工作空间（编程错误，不应出现）。
var ErrNoWorkspace = errors.New("context 缺少工作空间")

func wsOf(ctx context.Context) (int64, error) {
	id, ok := reqctx.WorkspaceID(ctx)
	if !ok {
		return 0, ErrNoWorkspace
	}
	return id, nil
}

func int8Ptr(v pgtype.Int8) *int64 {
	if !v.Valid {
		return nil
	}
	return &v.Int64
}

func toScene(r sqlc.Scene) domain.Scene {
	s := domain.Scene{
		ID: r.ID, WorkspaceID: r.WorkspaceID, Code: r.SceneCode, Name: r.Name, Description: r.Description,
		TaskType: r.TaskType, Status: r.Status, ActiveVersionID: int8Ptr(r.ActiveVersionID), ActivatedBy: r.ActivatedBy.String,
		CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.ActivatedAt.Valid {
		t := r.ActivatedAt.Time
		s.ActivatedAt = &t
	}
	return s
}

func toVersion(r sqlc.SceneVersion) (domain.SceneVersion, error) {
	v := domain.SceneVersion{
		ID: r.ID, WorkspaceID: r.WorkspaceID, SceneID: r.SceneID, VersionNo: r.VersionNo,
		ModelID: r.ModelID, FallbackModelID: int8Ptr(r.FallbackModelID),
		TimeoutMS: r.TimeoutMs, RetryTimes: r.RetryTimes, Status: r.Status, Remark: r.Remark,
		CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt,
	}
	if err := json.Unmarshal(r.PromptTemplate, &v.Messages); err != nil {
		return v, err
	}
	if err := json.Unmarshal(r.VariableDefs, &v.Variables); err != nil {
		return v, err
	}
	if err := json.Unmarshal(r.Params, &v.Params); err != nil {
		return v, err
	}
	return v, nil
}

func (r *sceneRepository) List(ctx context.Context) ([]domain.Scene, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.Scene
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.ListScenes(ctx, ws)
		for _, row := range rows {
			s := toScene(row.Scene)
			if row.ActiveVersionNo.Valid {
				s.ActiveVersionNo = &row.ActiveVersionNo.Int32
			}
			if row.ActiveModelID.Valid {
				s.ActiveModelID = &row.ActiveModelID.Int64
			}
			if row.ActiveFallbackModelID.Valid {
				s.ActiveFallbackModelID = &row.ActiveFallbackModelID.Int64
			}
			out = append(out, s)
		}
		return err
	})
	return out, mapErr(err)
}

func (r *sceneRepository) Get(ctx context.Context, id int64) (*domain.Scene, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out domain.Scene
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.GetScene(ctx, sqlc.GetSceneParams{WorkspaceID: ws, ID: id})
		out = toScene(row)
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *sceneRepository) Create(ctx context.Context, s *domain.Scene) (*domain.Scene, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out domain.Scene
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.CreateScene(ctx, sqlc.CreateSceneParams{
			WorkspaceID: ws, SceneCode: s.Code, Name: s.Name, Description: s.Description, TaskType: s.TaskType, CreatedBy: s.CreatedBy,
		})
		out = toScene(row)
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *sceneRepository) Update(ctx context.Context, id int64, code, name, description string) (*domain.Scene, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out domain.Scene
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.UpdateScene(ctx, sqlc.UpdateSceneParams{WorkspaceID: ws, ID: id, Name: name, Description: description, SceneCode: code})
		out = toScene(row)
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *sceneRepository) Delete(ctx context.Context, id int64) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	return mapErr(withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		n, err := q.DeleteScene(ctx, sqlc.DeleteSceneParams{WorkspaceID: ws, ID: id})
		if err == nil && n == 0 {
			return domain.ErrNotFound
		}
		return err
	}))
}

func (r *sceneRepository) CreateVersion(ctx context.Context, sceneID int64, v *domain.SceneVersion, expectLatestID *int64) (*domain.SceneVersion, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	tpl, _ := json.Marshal(v.Messages)
	defs, _ := json.Marshal(v.Variables)
	params := v.Params
	if params == nil {
		params = map[string]any{}
	}
	pj, _ := json.Marshal(params)
	fb := pgtype.Int8{}
	if v.FallbackModelID != nil {
		fb = pgtype.Int8{Int64: *v.FallbackModelID, Valid: true}
	}
	var out domain.SceneVersion
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		// 行锁串行化同一 Scene 的版本号分配
		if _, err := q.LockScene(ctx, sqlc.LockSceneParams{WorkspaceID: ws, ID: sceneID}); err != nil {
			return err
		}
		if expectLatestID != nil {
			latest, err := q.GetLatestSceneVersionID(ctx, sceneID)
			if errors.Is(err, pgx.ErrNoRows) {
				latest, err = 0, nil
			}
			if err != nil {
				return err
			}
			if latest != *expectLatestID {
				return domain.ErrConflict
			}
		}
		no, err := q.NextVersionNo(ctx, sceneID)
		if err != nil {
			return err
		}
		row, err := q.CreateSceneVersion(ctx, sqlc.CreateSceneVersionParams{
			WorkspaceID: ws, SceneID: sceneID, VersionNo: no, PromptTemplate: tpl, VariableDefs: defs, Params: pj,
			ModelID: v.ModelID, FallbackModelID: fb, TimeoutMs: v.TimeoutMS, RetryTimes: v.RetryTimes,
			Remark: v.Remark, CreatedBy: v.CreatedBy,
		})
		if err != nil {
			return err
		}
		out, err = toVersion(row)
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *sceneRepository) UpdateVersion(ctx context.Context, sceneID, versionID int64, v *domain.SceneVersion) (*domain.SceneVersion, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	tpl, _ := json.Marshal(v.Messages)
	defs, _ := json.Marshal(v.Variables)
	params := v.Params
	if params == nil {
		params = map[string]any{}
	}
	pj, _ := json.Marshal(params)
	fb := pgtype.Int8{}
	if v.FallbackModelID != nil {
		fb = pgtype.Int8{Int64: *v.FallbackModelID, Valid: true}
	}
	var out domain.SceneVersion
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.UpdateSceneVersion(ctx, sqlc.UpdateSceneVersionParams{
			WorkspaceID: ws, SceneID: sceneID, ID: versionID, PromptTemplate: tpl, VariableDefs: defs, Params: pj,
			ModelID: v.ModelID, FallbackModelID: fb, TimeoutMs: v.TimeoutMS, RetryTimes: v.RetryTimes, Remark: v.Remark,
		})
		if err != nil {
			return err
		}
		out, err = toVersion(row)
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *sceneRepository) ListVersions(ctx context.Context, sceneID int64) ([]domain.SceneVersion, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.SceneVersion
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.ListSceneVersions(ctx, sqlc.ListSceneVersionsParams{WorkspaceID: ws, SceneID: sceneID})
		if err != nil {
			return err
		}
		for _, row := range rows {
			v, err := toVersion(row)
			if err != nil {
				return err
			}
			out = append(out, v)
		}
		return nil
	})
	return out, mapErr(err)
}

func (r *sceneRepository) GetVersion(ctx context.Context, sceneID, versionID int64) (*domain.SceneVersion, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out domain.SceneVersion
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.GetSceneVersion(ctx, sqlc.GetSceneVersionParams{WorkspaceID: ws, SceneID: sceneID, ID: versionID})
		if err != nil {
			return err
		}
		out, err = toVersion(row)
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *sceneRepository) ArchiveVersion(ctx context.Context, sceneID, versionID int64) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	return mapErr(withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		n, err := q.SetSceneVersionStatus(ctx, sqlc.SetSceneVersionStatusParams{
			WorkspaceID: ws, SceneID: sceneID, ID: versionID, Status: domain.VersionArchived,
		})
		if err == nil && n == 0 {
			return domain.ErrNotFound
		}
		return err
	}))
}

func (r *sceneRepository) Activate(ctx context.Context, sceneID, versionID int64, operator string) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	return mapErr(withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		// 行锁内读取当前生效版本，保证 from → to 的事件链不会因并发切换而错位
		from, err := q.LockSceneActive(ctx, sqlc.LockSceneActiveParams{WorkspaceID: ws, ID: sceneID})
		if err != nil {
			return err
		}
		if from.Valid && from.Int64 == versionID {
			return nil
		}
		n, err := q.ActivateSceneVersion(ctx, sqlc.ActivateSceneVersionParams{
			WorkspaceID: ws, ID: sceneID, ActiveVersionID: pgtype.Int8{Int64: versionID, Valid: true},
			ActivatedBy: pgtype.Text{String: operator, Valid: true},
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return q.InsertSceneActivation(ctx, sqlc.InsertSceneActivationParams{
			WorkspaceID: ws, SceneID: sceneID, FromVersionID: from, ToVersionID: versionID, Operator: operator,
		})
	}))
}

func (r *sceneRepository) ListActivations(ctx context.Context, sceneID int64) ([]domain.SceneActivation, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.SceneActivation
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.ListSceneActivations(ctx, sqlc.ListSceneActivationsParams{WorkspaceID: ws, SceneID: sceneID})
		for _, row := range rows {
			out = append(out, domain.SceneActivation{
				ID: row.ID, SceneID: row.SceneID, FromVersionID: int8Ptr(row.FromVersionID),
				ToVersionID: row.ToVersionID, Operator: row.Operator, CreatedAt: row.CreatedAt,
			})
		}
		return err
	})
	return out, mapErr(err)
}

func (r *sceneRepository) ListInfos(ctx context.Context, workspaceID int64) ([]domain.SceneInfo, error) {
	var out []domain.SceneInfo
	err := withWorkspace(ctx, r.pool, workspaceID, func(q *sqlc.Queries) error {
		rows, err := q.ListActiveSceneInfos(ctx, workspaceID)
		for _, row := range rows {
			vars := []domain.VariableDef{}
			_ = json.Unmarshal(row.VariableDefs, &vars)
			if vars == nil {
				vars = []domain.VariableDef{}
			}
			out = append(out, domain.SceneInfo{Code: row.SceneCode, TaskType: row.TaskType, Description: domain.SceneDisplayDesc(row.Name, row.Description), Variables: vars})
		}
		return err
	})
	return out, mapErr(err)
}

func (r *sceneRepository) resolve(ctx context.Context, q *sqlc.Queries, modelID int64) (*domain.ResolvedModel, error) {
	m, err := q.GetModelAny(ctx, modelID)
	if err != nil {
		return nil, err
	}
	p, err := q.GetProviderAny(ctx, m.ProviderID)
	if err != nil {
		return nil, err
	}
	return &domain.ResolvedModel{Model: *toModel(m), Provider: *toProvider(p)}, nil
}

func (r *sceneRepository) LoadRuntime(ctx context.Context, workspaceID int64, sceneCode string) (*domain.SceneRuntime, error) {
	return r.loadRuntime(ctx, workspaceID, sceneCode, 0)
}

// LoadVersionRuntime 加载指定版本号（未归档）的运行时视图，不要求其为生效版本。
func (r *sceneRepository) LoadVersionRuntime(ctx context.Context, workspaceID int64, sceneCode string, versionNo int32) (*domain.SceneRuntime, error) {
	return r.loadRuntime(ctx, workspaceID, sceneCode, versionNo)
}

// loadRuntime versionNo 为 0 取生效版本；否则取该版本号（已归档视为不存在）。
func (r *sceneRepository) loadRuntime(ctx context.Context, workspaceID int64, sceneCode string, versionNo int32) (*domain.SceneRuntime, error) {
	var out domain.SceneRuntime
	err := withWorkspace(ctx, r.pool, workspaceID, func(q *sqlc.Queries) error {
		sc, err := q.GetSceneByCode(ctx, sqlc.GetSceneByCodeParams{WorkspaceID: workspaceID, SceneCode: sceneCode})
		if err != nil {
			return err
		}
		if sc.Status != "active" {
			return domain.ErrNotFound
		}
		var vr sqlc.SceneVersion
		if versionNo > 0 {
			vr, err = q.GetSceneVersionByNo(ctx, sqlc.GetSceneVersionByNoParams{WorkspaceID: workspaceID, SceneID: sc.ID, VersionNo: versionNo})
			if err == nil && vr.Status == domain.VersionArchived {
				return domain.ErrNotFound
			}
		} else {
			if !sc.ActiveVersionID.Valid {
				return domain.ErrNotFound
			}
			vr, err = q.GetSceneVersionByID(ctx, sqlc.GetSceneVersionByIDParams{WorkspaceID: workspaceID, ID: sc.ActiveVersionID.Int64})
		}
		if err != nil {
			return err
		}
		v, err := toVersion(vr)
		if err != nil {
			return err
		}
		primary, err := r.resolve(ctx, q, v.ModelID)
		if err != nil {
			return err
		}
		out = domain.SceneRuntime{Scene: toScene(sc), Version: v, Primary: *primary}
		if v.FallbackModelID != nil {
			if out.Fallback, err = r.resolve(ctx, q, *v.FallbackModelID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

// ModelUsable 当前工作空间内模型与其供应商是否均存在且启用。
func (r *sceneRepository) ModelUsable(ctx context.Context, modelID int64) (bool, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return false, err
	}
	usable := false
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		m, err := q.GetModel(ctx, sqlc.GetModelParams{WorkspaceID: ws, ID: modelID})
		if err != nil {
			return err
		}
		p, err := q.GetProvider(ctx, sqlc.GetProviderParams{WorkspaceID: ws, ID: m.ProviderID})
		if err != nil {
			return err
		}
		usable = m.Status == domain.StatusActive && p.Status == domain.StatusActive
		return nil
	})
	if err != nil {
		if e := mapErr(err); errors.Is(e, domain.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return usable, nil
}
