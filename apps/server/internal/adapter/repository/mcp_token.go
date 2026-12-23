package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/usecase/port"
)

type mcpTokenRepository struct{ pool *pgxpool.Pool }

func NewMcpTokenRepository(pool *pgxpool.Pool) port.McpTokenRepository {
	return &mcpTokenRepository{pool: pool}
}

func toMcpToken(r sqlc.McpToken) domain.McpToken {
	return domain.McpToken{
		ID: r.ID, WorkspaceID: r.WorkspaceID, UserID: r.UserID, Name: r.Name, TokenPrefix: r.TokenPrefix, Enc: r.TokenEnc.String,
		Status: r.Status, ExpireAt: tsPtr(r.ExpireAt), LastUsedAt: tsPtr(r.LastUsedAt),
		CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func (r *mcpTokenRepository) List(ctx context.Context) ([]domain.McpToken, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.McpToken
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.ListMcpTokens(ctx, ws)
		for _, row := range rows {
			out = append(out, toMcpToken(row))
		}
		return err
	})
	return out, mapErr(err)
}

func (r *mcpTokenRepository) Get(ctx context.Context, id int64) (*domain.McpToken, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out domain.McpToken
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.GetMcpToken(ctx, sqlc.GetMcpTokenParams{WorkspaceID: ws, ID: id})
		out = toMcpToken(row)
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *mcpTokenRepository) Create(ctx context.Context, t *domain.McpToken, hash string) (*domain.McpToken, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out domain.McpToken
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.CreateMcpToken(ctx, sqlc.CreateMcpTokenParams{
			WorkspaceID: ws, UserID: t.UserID, Name: t.Name, TokenHash: hash, TokenPrefix: t.TokenPrefix,
			ExpireAt: tsArg(t.ExpireAt), CreatedBy: t.CreatedBy,
			TokenEnc: pgtype.Text{String: t.Enc, Valid: t.Enc != ""},
		})
		if err != nil {
			return err
		}
		out = toMcpToken(row)
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionMcpTokenCreate, TargetType: "mcp_token", TargetID: idStr(row.ID), TargetName: row.Name, WorkspaceID: ws,
			Summary: "创建 MCP 令牌 " + row.Name, Detail: map[string]any{"userId": t.UserID, "prefix": t.TokenPrefix, "expireAt": t.ExpireAt},
		})
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *mcpTokenRepository) SetStatus(ctx context.Context, id int64, status string) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	return mapErr(withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		name := ""
		if row, err := q.GetMcpToken(ctx, sqlc.GetMcpTokenParams{WorkspaceID: ws, ID: id}); err == nil {
			name = row.Name
		}
		n, err := q.SetMcpTokenStatus(ctx, sqlc.SetMcpTokenStatusParams{WorkspaceID: ws, ID: id, Status: status})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionMcpTokenSetStatus, TargetType: "mcp_token", TargetID: idStr(id), TargetName: name, WorkspaceID: ws,
			Summary: statusLabel(status) + " MCP 令牌 " + name, Detail: map[string]any{"status": status},
		})
	}))
}

func (r *mcpTokenRepository) Delete(ctx context.Context, id int64) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	return mapErr(withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		name := ""
		if row, err := q.GetMcpToken(ctx, sqlc.GetMcpTokenParams{WorkspaceID: ws, ID: id}); err == nil {
			name = row.Name
		}
		n, err := q.DeleteMcpToken(ctx, sqlc.DeleteMcpTokenParams{WorkspaceID: ws, ID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionMcpTokenDelete, TargetType: "mcp_token", TargetID: idStr(id), TargetName: name, WorkspaceID: ws,
			Summary: "删除 MCP 令牌 " + name,
		})
	}))
}

func (r *mcpTokenRepository) FindByHash(ctx context.Context, hash string) (*domain.McpToken, error) {
	var out domain.McpToken
	err := withBypass(ctx, r.pool, func(q *sqlc.Queries) error {
		row, err := q.FindMcpTokenByHash(ctx, hash)
		out = toMcpToken(row)
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *mcpTokenRepository) Touch(ctx context.Context, id int64, at time.Time) error {
	return withBypass(ctx, r.pool, func(q *sqlc.Queries) error {
		return q.TouchMcpToken(ctx, sqlc.TouchMcpTokenParams{ID: id, LastUsedAt: tsArg(&at)})
	})
}
