package repository

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/usecase/port"
)

// 模型为工作空间级资源：所有访问经 withWorkspace，由 RLS 兜底隔离。
type modelRepository struct{ pool *pgxpool.Pool }

func NewModelRepository(pool *pgxpool.Pool) port.ModelRepository {
	return &modelRepository{pool: pool}
}

func toModel(r sqlc.Model) *domain.Model {
	caps := r.Capabilities
	if caps == nil {
		caps = []string{}
	}
	dp := map[string]any{}
	if len(r.DefaultParams) > 0 {
		_ = json.Unmarshal(r.DefaultParams, &dp)
		if dp == nil {
			dp = map[string]any{}
		}
	}
	return &domain.Model{
		DefaultParams: dp,
		Pricing:       domain.Pricing{Input: r.PriceInput, Output: r.PriceOutput, CacheHit: r.PriceCacheHit, CacheWrite: r.PriceCacheWrite},
		ID:            r.ID, ProviderID: r.ProviderID, Name: r.Name, ModelID: r.ModelID, TaskType: r.TaskType,
		ContextLength: r.ContextLength, Capabilities: caps, Status: r.Status, CreatedBy: r.CreatedBy,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func (r *modelRepository) List(ctx context.Context, providerID *int64) ([]domain.Model, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	arg := sqlc.ListModelsParams{WorkspaceID: ws}
	if providerID != nil {
		arg.ProviderID = pgtype.Int8{Int64: *providerID, Valid: true}
	}
	out := []domain.Model{}
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.ListModels(ctx, arg)
		for _, row := range rows {
			out = append(out, *toModel(row))
		}
		return err
	})
	return out, mapErr(err)
}

func (r *modelRepository) Get(ctx context.Context, id int64) (*domain.Model, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out *domain.Model
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.GetModel(ctx, sqlc.GetModelParams{WorkspaceID: ws, ID: id})
		if err == nil {
			out = toModel(row)
		}
		return err
	})
	return out, mapErr(err)
}

func (r *modelRepository) Create(ctx context.Context, m *domain.Model) (*domain.Model, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out *domain.Model
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		dp, err := marshalParams(m.DefaultParams)
		if err != nil {
			return err
		}
		row, err := q.CreateModel(ctx, sqlc.CreateModelParams{
			WorkspaceID: ws, ProviderID: m.ProviderID, Name: m.Name, ModelID: m.ModelID,
			ContextLength: m.ContextLength, Capabilities: m.Capabilities, DefaultParams: dp, CreatedBy: m.CreatedBy,
			PriceInput: m.Pricing.Input, PriceOutput: m.Pricing.Output, PriceCacheHit: m.Pricing.CacheHit, PriceCacheWrite: m.Pricing.CacheWrite,
		})
		if err == nil {
			out = toModel(row)
		}
		return err
	})
	return out, mapErr(err)
}

func (r *modelRepository) Update(ctx context.Context, id int64, name string, contextLength int32, capabilities []string, defaultParams map[string]any, pricing domain.Pricing) (*domain.Model, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out *domain.Model
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		dp, err := marshalParams(defaultParams)
		if err != nil {
			return err
		}
		row, err := q.UpdateModel(ctx, sqlc.UpdateModelParams{WorkspaceID: ws, ID: id, Name: name, ContextLength: contextLength, Capabilities: capabilities, DefaultParams: dp,
			PriceInput: pricing.Input, PriceOutput: pricing.Output, PriceCacheHit: pricing.CacheHit, PriceCacheWrite: pricing.CacheWrite})
		if err == nil {
			out = toModel(row)
		}
		return err
	})
	return out, mapErr(err)
}

func (r *modelRepository) SetStatus(ctx context.Context, id int64, status string) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	return affected(withWorkspaceN(ctx, r.pool, ws, func(q *sqlc.Queries) (int64, error) {
		return q.SetModelStatus(ctx, sqlc.SetModelStatusParams{WorkspaceID: ws, ID: id, Status: status})
	}))
}

func (r *modelRepository) Delete(ctx context.Context, id int64) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	return affected(withWorkspaceN(ctx, r.pool, ws, func(q *sqlc.Queries) (int64, error) {
		return q.DeleteModel(ctx, sqlc.DeleteModelParams{WorkspaceID: ws, ID: id})
	}))
}

// IsReferenced 模型是否被任一工作空间的 Scene 版本引用（跨空间，使用 RLS 绕过）。
func (r *modelRepository) IsReferenced(ctx context.Context, id int64) (bool, error) {
	var ref bool
	err := withBypass(ctx, r.pool, func(q *sqlc.Queries) error {
		var err error
		ref, err = q.IsModelReferenced(ctx, id)
		return err
	})
	return ref, err
}

func (r *modelRepository) SetStatusBatch(ctx context.Context, ids []int64, status string) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	return affected(withWorkspaceN(ctx, r.pool, ws, func(q *sqlc.Queries) (int64, error) {
		return q.SetModelsStatus(ctx, sqlc.SetModelsStatusParams{WorkspaceID: ws, Ids: ids, Status: status})
	}))
}

func (r *modelRepository) ActiveSceneUsage(ctx context.Context, ids []int64) ([]domain.ModelSceneUsage, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	want := make(map[int64]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	out := []domain.ModelSceneUsage{}
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.ListActiveSceneUsageByModels(ctx, sqlc.ListActiveSceneUsageByModelsParams{WorkspaceID: ws, Ids: ids})
		for _, row := range rows {
			if want[row.ModelID] {
				out = append(out, domain.ModelSceneUsage{ModelID: row.ModelID, SceneID: row.SceneID, VersionID: row.VersionID, TaskType: row.TaskType, SceneCode: row.SceneCode, SceneName: row.SceneName, VersionNo: row.VersionNo})
			}
			if row.FallbackModelID.Valid && want[row.FallbackModelID.Int64] {
				out = append(out, domain.ModelSceneUsage{ModelID: row.FallbackModelID.Int64, SceneID: row.SceneID, VersionID: row.VersionID, TaskType: row.TaskType, SceneCode: row.SceneCode, SceneName: row.SceneName, VersionNo: row.VersionNo, Fallback: true})
			}
		}
		return err
	})
	return out, mapErr(err)
}

func marshalParams(p map[string]any) ([]byte, error) {
	if p == nil {
		p = map[string]any{}
	}
	return json.Marshal(p)
}
