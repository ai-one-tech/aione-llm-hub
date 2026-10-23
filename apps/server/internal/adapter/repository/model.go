package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/usecase/port"
)

type modelRepository struct {
	q    *sqlc.Queries
	pool *pgxpool.Pool
}

func NewModelRepository(pool *pgxpool.Pool) port.ModelRepository {
	return &modelRepository{q: sqlc.New(pool), pool: pool}
}

func toModel(r sqlc.Model) *domain.Model {
	caps := r.Capabilities
	if caps == nil {
		caps = []string{}
	}
	return &domain.Model{
		ID: r.ID, ProviderID: r.ProviderID, Name: r.Name, ModelID: r.ModelID, TaskType: r.TaskType,
		ContextLength: r.ContextLength, Capabilities: caps, Status: r.Status, CreatedBy: r.CreatedBy,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func (r *modelRepository) List(ctx context.Context, providerID *int64) ([]domain.Model, error) {
	arg := pgtype.Int8{}
	if providerID != nil {
		arg = pgtype.Int8{Int64: *providerID, Valid: true}
	}
	rows, err := r.q.ListModels(ctx, arg)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Model, 0, len(rows))
	for _, row := range rows {
		out = append(out, *toModel(row))
	}
	return out, nil
}

func (r *modelRepository) Get(ctx context.Context, id int64) (*domain.Model, error) {
	row, err := r.q.GetModel(ctx, id)
	if err != nil {
		return nil, mapErr(err)
	}
	return toModel(row), nil
}

func (r *modelRepository) Create(ctx context.Context, m *domain.Model) (*domain.Model, error) {
	row, err := r.q.CreateModel(ctx, sqlc.CreateModelParams{
		ProviderID: m.ProviderID, Name: m.Name, ModelID: m.ModelID,
		ContextLength: m.ContextLength, Capabilities: m.Capabilities, CreatedBy: m.CreatedBy,
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return toModel(row), nil
}

func (r *modelRepository) Update(ctx context.Context, id int64, name string, contextLength int32, capabilities []string) (*domain.Model, error) {
	row, err := r.q.UpdateModel(ctx, sqlc.UpdateModelParams{ID: id, Name: name, ContextLength: contextLength, Capabilities: capabilities})
	if err != nil {
		return nil, mapErr(err)
	}
	return toModel(row), nil
}

func (r *modelRepository) SetStatus(ctx context.Context, id int64, status string) error {
	n, err := r.q.SetModelStatus(ctx, sqlc.SetModelStatusParams{ID: id, Status: status})
	if err != nil {
		return mapErr(err)
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *modelRepository) Delete(ctx context.Context, id int64) error {
	n, err := r.q.DeleteModel(ctx, id)
	if err != nil {
		return mapErr(err)
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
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
