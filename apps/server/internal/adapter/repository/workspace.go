// Package repository 是存储端口的 PostgreSQL 实现，sqlc 生成类型不越出本包。
package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/usecase/port"
)

type workspaceRepository struct {
	q *sqlc.Queries
}

// NewWorkspaceRepository 创建工作空间仓储。
func NewWorkspaceRepository(pool *pgxpool.Pool) port.WorkspaceRepository {
	return &workspaceRepository{q: sqlc.New(pool)}
}

func toWorkspace(r sqlc.Workspace) domain.Workspace {
	return domain.Workspace{
		ID: r.ID, Code: r.Code, Name: r.Name, CreatedBy: r.CreatedBy,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func (r *workspaceRepository) List(ctx context.Context) ([]domain.Workspace, error) {
	rows, err := r.q.ListWorkspaces(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Workspace, 0, len(rows))
	for _, row := range rows {
		out = append(out, toWorkspace(row))
	}
	return out, nil
}

func (r *workspaceRepository) Get(ctx context.Context, id int64) (*domain.Workspace, error) {
	row, err := r.q.GetWorkspace(ctx, id)
	if err != nil {
		return nil, mapErr(err)
	}
	w := toWorkspace(row)
	return &w, nil
}

func (r *workspaceRepository) Create(ctx context.Context, code, name, createdBy string) (*domain.Workspace, error) {
	row, err := r.q.CreateWorkspace(ctx, sqlc.CreateWorkspaceParams{Code: code, Name: name, CreatedBy: createdBy})
	if err != nil {
		return nil, mapErr(err)
	}
	w := toWorkspace(row)
	return &w, nil
}

func (r *workspaceRepository) Update(ctx context.Context, id int64, name string) (*domain.Workspace, error) {
	row, err := r.q.UpdateWorkspace(ctx, sqlc.UpdateWorkspaceParams{ID: id, Name: name})
	if err != nil {
		return nil, mapErr(err)
	}
	w := toWorkspace(row)
	return &w, nil
}

func (r *workspaceRepository) Delete(ctx context.Context, id int64) error {
	n, err := r.q.DeleteWorkspace(ctx, id)
	if err != nil {
		return mapErr(err)
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}
