// Package repository 是存储端口的 PostgreSQL 实现，sqlc 生成类型不越出本包。
package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/usecase/port"
)

type workspaceRepository struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
}

// NewWorkspaceRepository 创建工作空间仓储。
func NewWorkspaceRepository(pool *pgxpool.Pool) port.WorkspaceRepository {
	return &workspaceRepository{pool: pool, q: sqlc.New(pool)}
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
	var out domain.Workspace
	err := withTx(ctx, r.pool, func(q *sqlc.Queries) error {
		row, err := q.CreateWorkspace(ctx, sqlc.CreateWorkspaceParams{Code: code, Name: name, CreatedBy: createdBy})
		if err != nil {
			return err
		}
		out = toWorkspace(row)
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionWorkspaceCreate, TargetType: "workspace", TargetID: idStr(row.ID), TargetName: name, WorkspaceID: row.ID,
			Summary: "创建工作空间 " + name, Detail: map[string]any{"code": code},
		})
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *workspaceRepository) Update(ctx context.Context, id int64, name string) (*domain.Workspace, error) {
	var out domain.Workspace
	err := withTx(ctx, r.pool, func(q *sqlc.Queries) error {
		row, err := q.UpdateWorkspace(ctx, sqlc.UpdateWorkspaceParams{ID: id, Name: name})
		if err != nil {
			return err
		}
		out = toWorkspace(row)
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionWorkspaceUpdate, TargetType: "workspace", TargetID: idStr(id), TargetName: name, WorkspaceID: id,
			Summary: "更新工作空间 " + name, Detail: map[string]any{"changedFields": []string{"name"}, "name": name},
		})
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *workspaceRepository) Delete(ctx context.Context, id int64) error {
	return mapErr(withTx(ctx, r.pool, func(q *sqlc.Queries) error {
		name := ""
		if w, err := q.GetWorkspace(ctx, id); err == nil {
			name = w.Name
		}
		n, err := q.DeleteWorkspace(ctx, id)
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionWorkspaceDelete, TargetType: "workspace", TargetID: idStr(id), TargetName: name, WorkspaceID: id,
			Summary: "删除工作空间 " + name,
		})
	}))
}
