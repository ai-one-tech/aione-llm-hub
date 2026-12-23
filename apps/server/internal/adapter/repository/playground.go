package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/usecase/port"
)

type playgroundRepository struct{ pool *pgxpool.Pool }

func NewPlaygroundRepository(pool *pgxpool.Pool) port.PlaygroundRepository {
	return &playgroundRepository{pool: pool}
}

func toPlaygroundSession(r sqlc.PlaygroundSession) domain.PlaygroundSession {
	opts := map[string]any{}
	_ = json.Unmarshal(r.Options, &opts)
	if opts == nil {
		opts = map[string]any{}
	}
	return domain.PlaygroundSession{
		ID: r.ID, WorkspaceID: r.WorkspaceID, CreatedBy: r.CreatedBy, Title: r.Title, ApiKeyID: r.ApiKeyID,
		SceneCode: r.SceneCode, InputMode: r.InputMode, Options: opts, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func toPlaygroundMessage(r sqlc.PlaygroundMessage) domain.PlaygroundMessage {
	return domain.PlaygroundMessage{
		ID: r.ID, SessionID: r.SessionID, Role: r.Role, Content: r.Content, Status: r.Status, ErrorMsg: r.ErrorMsg,
		TraceID: r.TraceID, BizID: r.BizID, LatencyMS: r.LatencyMs, FirstTokenMS: r.FirstTokenMs,
		PromptTokens: r.PromptTokens, CompletionTokens: r.CompletionTokens, Debug: r.Debug, RawResponse: r.RawResponse, CreatedAt: r.CreatedAt,
	}
}

func optionsJSON(m map[string]any) []byte {
	b, err := json.Marshal(m)
	if err != nil || m == nil {
		return []byte("{}")
	}
	return b
}

func (r *playgroundRepository) List(ctx context.Context, owner string, limit, offset int) ([]domain.PlaygroundSession, int64, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, 0, err
	}
	var out []domain.PlaygroundSession
	var total int64
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		var err error
		if total, err = q.CountPlaygroundSessions(ctx, sqlc.CountPlaygroundSessionsParams{WorkspaceID: ws, CreatedBy: owner}); err != nil {
			return err
		}
		rows, err := q.ListPlaygroundSessions(ctx, sqlc.ListPlaygroundSessionsParams{WorkspaceID: ws, CreatedBy: owner, Limit: int32(limit), Offset: int32(offset)})
		for _, row := range rows {
			out = append(out, toPlaygroundSession(row))
		}
		return err
	})
	return out, total, mapErr(err)
}

func (r *playgroundRepository) Get(ctx context.Context, owner string, id int64) (*domain.PlaygroundSession, []domain.PlaygroundMessage, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, nil, err
	}
	var s domain.PlaygroundSession
	var msgs []domain.PlaygroundMessage
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.GetPlaygroundSession(ctx, sqlc.GetPlaygroundSessionParams{WorkspaceID: ws, CreatedBy: owner, ID: id})
		if err != nil {
			return err
		}
		s = toPlaygroundSession(row)
		ms, err := q.ListPlaygroundMessages(ctx, sqlc.ListPlaygroundMessagesParams{WorkspaceID: ws, SessionID: id})
		for _, m := range ms {
			msgs = append(msgs, toPlaygroundMessage(m))
		}
		return err
	})
	if err != nil {
		return nil, nil, mapErr(err)
	}
	return &s, msgs, nil
}

func (r *playgroundRepository) Create(ctx context.Context, s *domain.PlaygroundSession) (*domain.PlaygroundSession, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out domain.PlaygroundSession
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.CreatePlaygroundSession(ctx, sqlc.CreatePlaygroundSessionParams{
			WorkspaceID: ws, CreatedBy: s.CreatedBy, Title: s.Title, ApiKeyID: s.ApiKeyID, SceneCode: s.SceneCode,
			InputMode: s.InputMode, Options: optionsJSON(s.Options),
		})
		if err != nil {
			return err
		}
		out = toPlaygroundSession(row)
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionPlaygroundCreate, TargetType: "playground_session", TargetID: idStr(row.ID), TargetName: s.Title, WorkspaceID: ws,
			Summary: "创建调试台会话 " + s.Title, Detail: map[string]any{"sceneCode": s.SceneCode},
		})
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *playgroundRepository) Rename(ctx context.Context, owner string, id int64, title string) (*domain.PlaygroundSession, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, err
	}
	var out domain.PlaygroundSession
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		row, err := q.RenamePlaygroundSession(ctx, sqlc.RenamePlaygroundSessionParams{WorkspaceID: ws, CreatedBy: owner, ID: id, Title: title})
		out = toPlaygroundSession(row)
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

func (r *playgroundRepository) Append(ctx context.Context, owner string, id int64, s *domain.PlaygroundSession, msgs []domain.PlaygroundMessage) (*domain.PlaygroundSession, []domain.PlaygroundMessage, error) {
	ws, err := wsOf(ctx)
	if err != nil {
		return nil, nil, err
	}
	var out domain.PlaygroundSession
	var saved []domain.PlaygroundMessage
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		// 先按 owner 条件更新会话：不属于当前操作人则无行返回 → ErrNotFound，消息不会写入
		row, err := q.TouchPlaygroundSession(ctx, sqlc.TouchPlaygroundSessionParams{
			WorkspaceID: ws, CreatedBy: owner, ID: id, ApiKeyID: s.ApiKeyID, SceneCode: s.SceneCode,
			InputMode: s.InputMode, Options: optionsJSON(s.Options),
		})
		if err != nil {
			return err
		}
		out = toPlaygroundSession(row)
		for _, m := range msgs {
			mr, err := q.AddPlaygroundMessage(ctx, sqlc.AddPlaygroundMessageParams{
				SessionID: id, WorkspaceID: ws, Role: m.Role, Content: m.Content, Status: m.Status, ErrorMsg: m.ErrorMsg,
				TraceID: m.TraceID, BizID: m.BizID, LatencyMs: m.LatencyMS, FirstTokenMs: m.FirstTokenMS,
				PromptTokens: m.PromptTokens, CompletionTokens: m.CompletionTokens, Debug: []byte(m.Debug), RawResponse: m.RawResponse,
			})
			if err != nil {
				return err
			}
			saved = append(saved, toPlaygroundMessage(mr))
		}
		return nil
	})
	if err != nil {
		return nil, nil, mapErr(err)
	}
	return &out, saved, nil
}

func (r *playgroundRepository) Delete(ctx context.Context, owner string, id int64) error {
	ws, err := wsOf(ctx)
	if err != nil {
		return err
	}
	err = withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		n, err := q.DeletePlaygroundSession(ctx, sqlc.DeletePlaygroundSessionParams{WorkspaceID: ws, CreatedBy: owner, ID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionPlaygroundDelete, TargetType: "playground_session", TargetID: idStr(id), WorkspaceID: ws,
			Summary: fmt.Sprintf("删除调试台会话 #%d", id),
		})
	})
	return mapErr(err)
}
