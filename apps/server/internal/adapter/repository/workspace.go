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

func (r *workspaceRepository) List(ctx context.Context) ([]domain.Workspace, error) {
	rows, err := r.q.ListWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Workspace, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.Workspace{
			ID:        row.ID,
			Code:      row.Code,
			Name:      row.Name,
			CreatedBy: row.CreatedBy,
			CreatedAt: row.CreatedAt,
			UpdatedAt: row.UpdatedAt,
		})
	}
	return out, nil
}
