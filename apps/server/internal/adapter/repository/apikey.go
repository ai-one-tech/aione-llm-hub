package repository

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/usecase/port"
)

type apiKeyRepository struct{ pool *pgxpool.Pool }

func NewApiKeyRepository(pool *pgxpool.Pool) port.ApiKeyRepository {
	return &apiKeyRepository{pool: pool}
}

func tsPtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

func tsArg(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func toApiKey(r sqlc.ApiKey) domain.ApiKey {
	var wl []string
	_ = json.Unmarshal(r.SceneWhitelist, &wl)
	if wl == nil {
		wl = []string{}
	}
	return domain.ApiKey{
		ID: r.ID, WorkspaceID: r.WorkspaceID, Name: r.Name, Key: r.Key, Status: r.Status,
		ExpireAt: tsPtr(r.ExpireAt), SceneWhitelist: wl, LastUsedAt: tsPtr(r.LastUsedAt),
		CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func (r *apiKeyRepository) List(ctx context.Context) ([]domain.ApiKey, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.ApiKey
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.ListApiKeys(ctx, ws)
		for _, row := range rows {
			out = append(out, toApiKey(row))
		}
		return err
	})
	return out, mapErr(err)
}

func (r *apiKeyRepository) Get(ctx context.Context, id int64) (*domain.ApiKey, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out domain.ApiKey
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.GetApiKey(ctx, sqlc.GetApiKeyParams{WorkspaceID: ws, ID: id})
		out = toApiKey(row)
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *apiKeyRepository) Create(ctx context.Context, k *domain.ApiKey) (*domain.ApiKey, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	wl, _ := json.Marshal(k.SceneWhitelist)
	var out domain.ApiKey
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.CreateApiKey(ctx, sqlc.CreateApiKeyParams{
			WorkspaceID: ws, Name: k.Name, Key: k.Key, ExpireAt: tsArg(k.ExpireAt), SceneWhitelist: wl, CreatedBy: k.CreatedBy,
		})
		if err != nil {
			return err
		}
		out = toApiKey(row)
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionApiKeyCreate, TargetType: "api_key", TargetID: idStr(row.ID), TargetName: row.Name, WorkspaceID: ws,
			Summary: "创建虚拟密钥 " + row.Name, Detail: map[string]any{"expireAt": k.ExpireAt, "sceneWhitelist": k.SceneWhitelist},
		})
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *apiKeyRepository) Update(ctx context.Context, id int64, name string, expireAt *time.Time, whitelist []string) (*domain.ApiKey, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	wl, _ := json.Marshal(whitelist)
	var out domain.ApiKey
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.UpdateApiKey(ctx, sqlc.UpdateApiKeyParams{
			WorkspaceID: ws, ID: id, Name: name, ExpireAt: tsArg(expireAt), SceneWhitelist: wl,
		})
		if err != nil {
			return err
		}
		out = toApiKey(row)
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionApiKeyUpdate, TargetType: "api_key", TargetID: idStr(id), TargetName: row.Name, WorkspaceID: ws,
			Summary: "更新虚拟密钥 " + row.Name,
			Detail:  map[string]any{"changedFields": []string{"name", "expireAt", "sceneWhitelist"}, "name": name, "expireAt": expireAt, "sceneWhitelist": whitelist},
		})
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *apiKeyRepository) SetStatus(ctx context.Context, id int64, status string) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	return mapErr(withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		name := ""
		if row, err := q.GetApiKey(ctx, sqlc.GetApiKeyParams{WorkspaceID: ws, ID: id}); err == nil {
			name = row.Name
		}
		n, err := q.SetApiKeyStatus(ctx, sqlc.SetApiKeyStatusParams{WorkspaceID: ws, ID: id, Status: status})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionApiKeySetStatus, TargetType: "api_key", TargetID: idStr(id), TargetName: name, WorkspaceID: ws,
			Summary: statusLabel(status) + "虚拟密钥 " + name, Detail: map[string]any{"status": status},
		})
	}))
}

func (r *apiKeyRepository) Delete(ctx context.Context, id int64) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	return mapErr(withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		name := ""
		if row, err := q.GetApiKey(ctx, sqlc.GetApiKeyParams{WorkspaceID: ws, ID: id}); err == nil {
			name = row.Name
		}
		n, err := q.DeleteApiKey(ctx, sqlc.DeleteApiKeyParams{WorkspaceID: ws, ID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionApiKeyDelete, TargetType: "api_key", TargetID: idStr(id), TargetName: name, WorkspaceID: ws,
			Summary: "删除虚拟密钥 " + name,
		})
	}))
}

func (r *apiKeyRepository) FindByValue(ctx context.Context, key string) (*domain.ApiKey, error) {
	var out domain.ApiKey
	err := withBypass(ctx, r.pool, func(q *sqlc.Queries) error {
		row, err := q.FindApiKeyByValue(ctx, key)
		out = toApiKey(row)
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *apiKeyRepository) TouchLastUsed(ctx context.Context, ids []int64, at time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	return withBypass(ctx, r.pool, func(q *sqlc.Queries) error {
		return q.TouchApiKeys(ctx, sqlc.TouchApiKeysParams{Column1: ids, LastUsedAt: tsArg(&at)})
	})
}
