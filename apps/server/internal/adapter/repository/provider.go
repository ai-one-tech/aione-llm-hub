package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/usecase/port"
)

// 供应商为工作空间级资源：所有访问经 withWorkspace，由 RLS 兜底隔离。
type providerRepository struct{ pool *pgxpool.Pool }

func NewProviderRepository(pool *pgxpool.Pool) port.ProviderRepository {
	return &providerRepository{pool: pool}
}

func toProvider(r sqlc.Provider) *domain.Provider {
	return &domain.Provider{
		ID: r.ID, Name: r.Name, Type: r.Type, BaseURL: r.BaseUrl, Credential: r.Credential,
		Status: r.Status, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func (r *providerRepository) List(ctx context.Context) ([]domain.Provider, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	out := []domain.Provider{}
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.ListProviders(ctx, ws)
		for _, row := range rows {
			out = append(out, *toProvider(row))
		}
		return err
	})
	return out, mapErr(err)
}

func (r *providerRepository) Get(ctx context.Context, id int64) (*domain.Provider, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out *domain.Provider
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.GetProvider(ctx, sqlc.GetProviderParams{WorkspaceID: ws, ID: id})
		if err == nil {
			out = toProvider(row)
		}
		return err
	})
	return out, mapErr(err)
}

func (r *providerRepository) Create(ctx context.Context, p *domain.Provider) (*domain.Provider, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out *domain.Provider
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.CreateProvider(ctx, sqlc.CreateProviderParams{
			WorkspaceID: ws, Name: p.Name, Type: p.Type, BaseUrl: p.BaseURL, Credential: p.Credential, CreatedBy: p.CreatedBy,
		})
		if err != nil {
			return err
		}
		out = toProvider(row)
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionProviderCreate, TargetType: "provider", TargetID: idStr(row.ID), TargetName: row.Name, WorkspaceID: ws,
			Summary: "创建供应商 " + row.Name, Detail: map[string]any{"type": row.Type, "baseUrl": row.BaseUrl},
		})
	})
	return out, mapErr(err)
}

func (r *providerRepository) Update(ctx context.Context, id int64, name, baseURL, credential string) (*domain.Provider, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out *domain.Provider
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.UpdateProvider(ctx, sqlc.UpdateProviderParams{WorkspaceID: ws, ID: id, Name: name, BaseUrl: baseURL, Column5: credential})
		if err != nil {
			return err
		}
		out = toProvider(row)
		changed := []string{"name", "baseUrl"}
		if credential != "" {
			changed = append(changed, "credential")
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionProviderUpdate, TargetType: "provider", TargetID: idStr(id), TargetName: row.Name, WorkspaceID: ws,
			Summary: "更新供应商 " + row.Name, Detail: map[string]any{"changedFields": changed, "name": name, "baseUrl": baseURL},
		})
	})
	return out, mapErr(err)
}

func (r *providerRepository) SetStatus(ctx context.Context, id int64, status string) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	return affected(withWorkspaceN(ctx, r.pool, ws, func(q *sqlc.Queries) (int64, error) {
		name := ""
		if row, err := q.GetProvider(ctx, sqlc.GetProviderParams{WorkspaceID: ws, ID: id}); err == nil {
			name = row.Name
		}
		n, err := q.SetProviderStatus(ctx, sqlc.SetProviderStatusParams{WorkspaceID: ws, ID: id, Status: status})
		if err != nil {
			return 0, err
		}
		return n, auditAffected(ctx, q, n, audit.Entry{
			Action: audit.ActionProviderSetStatus, TargetType: "provider", TargetID: idStr(id), TargetName: name, WorkspaceID: ws,
			Summary: statusLabel(status) + "供应商 " + name, Detail: map[string]any{"status": status},
		})
	}))
}

// Delete 同一事务内先删除供应商下的模型，再删除供应商。
func (r *providerRepository) Delete(ctx context.Context, id int64) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	return affected(withWorkspaceN(ctx, r.pool, ws, func(q *sqlc.Queries) (int64, error) {
		name := ""
		if row, err := q.GetProvider(ctx, sqlc.GetProviderParams{WorkspaceID: ws, ID: id}); err == nil {
			name = row.Name
		}
		models, err := q.DeleteModelsOfProvider(ctx, sqlc.DeleteModelsOfProviderParams{WorkspaceID: ws, ProviderID: id})
		if err != nil {
			return 0, err
		}
		n, err := q.DeleteProvider(ctx, sqlc.DeleteProviderParams{WorkspaceID: ws, ID: id})
		if err != nil {
			return 0, err
		}
		return n, auditAffected(ctx, q, n, audit.Entry{
			Action: audit.ActionProviderDelete, TargetType: "provider", TargetID: idStr(id), TargetName: name, WorkspaceID: ws,
			Summary: "删除供应商 " + name, Detail: map[string]any{"modelsDeleted": models},
		})
	}))
}

// CountSceneRefs 返回引用该供应商模型的场景数。
func (r *providerRepository) CountSceneRefs(ctx context.Context, id int64) (int64, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return 0, err
	}
	var n int64
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		var err error
		n, err = q.CountSceneRefsOfProvider(ctx, sqlc.CountSceneRefsOfProviderParams{WorkspaceID: ws, ProviderID: id})
		return err
	})
	return n, err
}
