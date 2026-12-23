package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

// withTx 平台级表（无 RLS）使用的普通事务，不设置任何 GUC。
func withTx(ctx context.Context, pool *pgxpool.Pool, fn func(q *sqlc.Queries) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(sqlc.New(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// recordAudit 在调用方事务内写入审计记录；操作人、来源、IP 从 ctx 补全，detail 先脱敏。
// 返回错误应让整个业务事务回滚。
func recordAudit(ctx context.Context, q *sqlc.Queries, e audit.Entry) error {
	if e.Summary == "" || e.Action == "" {
		return errors.New("audit: action 与 summary 不能为空")
	}
	if reqctx.AuditMuted(ctx) {
		return nil // 批量场景由调用方写汇总
	}
	detail := []byte("{}")
	if len(e.Detail) > 0 {
		b, err := json.Marshal(audit.Redact(e.Detail))
		if err != nil {
			return err
		}
		// PG 的 text/jsonb 不接受 NUL：JSON 里的 \u0000 也会让 jsonb 入库失败
		detail = []byte(strings.ReplaceAll(string(b), `\u0000`, ""))
	}
	e.Summary, e.TargetID, e.TargetName = stripNUL(e.Summary), stripNUL(e.TargetID), stripNUL(e.TargetName)
	op := stripNUL(reqctx.Operator(ctx))
	if op == "" {
		op = audit.SourceSystem
	}
	var opID, wsID pgtype.Int8
	if id := reqctx.OperatorID(ctx); id != 0 {
		opID = pgtype.Int8{Int64: id, Valid: true}
	}
	if e.WorkspaceID != 0 {
		wsID = pgtype.Int8{Int64: e.WorkspaceID, Valid: true}
	}
	return q.InsertAuditLog(ctx, sqlc.InsertAuditLogParams{
		Operator: op, OperatorID: opID, WorkspaceID: wsID, Source: reqctx.Source(ctx), Ip: reqctx.ClientIP(ctx),
		Action: e.Action, TargetType: e.TargetType, TargetID: e.TargetID, TargetName: e.TargetName,
		Success: !e.Failed, Summary: e.Summary, Detail: detail,
	})
}

// auditAffected 仅在 :execrows 查询确有行受影响时记录审计，避免对“未找到”产生记录。
func auditAffected(ctx context.Context, q *sqlc.Queries, n int64, e audit.Entry) error {
	if n == 0 {
		return nil
	}
	return recordAudit(ctx, q, e)
}

func stripNUL(s string) string { return strings.ReplaceAll(s, "\x00", "") }

// escapeLike 转义 LIKE 通配符，使关键字按字面匹配（PG 默认转义符为反斜杠）。
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func idStr(id int64) string { return strconv.FormatInt(id, 10) }

func statusLabel(status string) string {
	if status == "active" {
		return "启用"
	}
	return "禁用"
}

type auditRepository struct{ pool *pgxpool.Pool }

// NewAuditRepository 创建审计日志仓储。
func NewAuditRepository(pool *pgxpool.Pool) port.AuditRepository { return &auditRepository{pool: pool} }

func (r *auditRepository) Record(ctx context.Context, e audit.Entry) error {
	return withTx(ctx, r.pool, func(q *sqlc.Queries) error { return recordAudit(ctx, q, e) })
}

func toAuditLog(a sqlc.AuditLog) domain.AuditLog {
	out := domain.AuditLog{
		ID: a.ID, CreatedAt: a.CreatedAt, Operator: a.Operator, Source: a.Source, IP: a.Ip, Action: a.Action,
		TargetType: a.TargetType, TargetID: a.TargetID, TargetName: a.TargetName, Success: a.Success,
		Summary: a.Summary, Detail: a.Detail,
	}
	if a.OperatorID.Valid {
		v := a.OperatorID.Int64
		out.OperatorID = &v
	}
	if a.WorkspaceID.Valid {
		v := a.WorkspaceID.Int64
		out.WorkspaceID = &v
	}
	return out
}

func txtOrNull(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

func tsOrNull(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func (r *auditRepository) List(ctx context.Context, f domain.AuditFilter, page, pageSize int) ([]domain.AuditLog, int64, error) {
	var ok pgtype.Bool
	if f.Success != nil {
		ok = pgtype.Bool{Bool: *f.Success, Valid: true}
	}
	q := sqlc.New(r.pool)
	total, err := q.CountAuditLogs(ctx, sqlc.CountAuditLogsParams{
		Operator: txtOrNull(f.Operator), Action: txtOrNull(f.Action), TargetType: txtOrNull(f.TargetType),
		Source: txtOrNull(f.Source), Success: ok, FromAt: tsOrNull(f.From), ToAt: tsOrNull(f.To), Keyword: txtOrNull(escapeLike(f.Keyword)),
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.ListAuditLogs(ctx, sqlc.ListAuditLogsParams{
		Operator: txtOrNull(f.Operator), Action: txtOrNull(f.Action), TargetType: txtOrNull(f.TargetType),
		Source: txtOrNull(f.Source), Success: ok, FromAt: tsOrNull(f.From), ToAt: tsOrNull(f.To), Keyword: txtOrNull(escapeLike(f.Keyword)),
		Lim: int32(pageSize), Off: int32((page - 1) * pageSize),
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]domain.AuditLog, 0, len(rows))
	for _, row := range rows {
		out = append(out, toAuditLog(row))
	}
	return out, total, nil
}

func (r *auditRepository) Get(ctx context.Context, id int64) (*domain.AuditLog, error) {
	row, err := sqlc.New(r.pool).GetAuditLog(ctx, id)
	if err != nil {
		return nil, mapErr(err)
	}
	a := toAuditLog(row)
	return &a, nil
}

func (r *auditRepository) Purge(ctx context.Context, before time.Time) (int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// 触发器仅在该 GUC 为 on 时放行 DELETE；事务级，提交后自动清除
	if _, err := tx.Exec(ctx, "SELECT set_config('app.audit_purge', 'on', true)"); err != nil {
		return 0, err
	}
	n, err := sqlc.New(tx).PurgeAuditLogs(ctx, before)
	if err != nil {
		return 0, err
	}
	return n, tx.Commit(ctx)
}
