package repository

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
)

// withWorkspace 在事务内设置 app.workspace_id（事务级，提交/回滚后自动清除）再执行 fn。
// 工作空间级仓储必须通过它访问数据库，不提供裸查询入口，与数据库 RLS 形成双保险。
func withWorkspace(ctx context.Context, pool *pgxpool.Pool, wsID int64, fn func(q *sqlc.Queries) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT set_config('app.workspace_id', $1, true)", strconv.FormatInt(wsID, 10)); err != nil {
		return err
	}
	if err := fn(sqlc.New(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// mapErr 将数据库错误映射为领域哨兵错误。
func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return domain.ErrConflict
	}
	return err
}

// withBypass 在事务内开启 RLS 绕过，仅用于必须跨工作空间的内部操作
// （API Key 按值反查、模型引用检查、日志批量写入）。
func withBypass(ctx context.Context, pool *pgxpool.Pool, fn func(q *sqlc.Queries) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT set_config('app.rls_bypass', 'on', true)"); err != nil {
		return err
	}
	if err := fn(sqlc.New(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// withWorkspaceN 同 withWorkspace，fn 返回受影响行数，供 :execrows 查询使用。
func withWorkspaceN(ctx context.Context, pool *pgxpool.Pool, wsID int64, fn func(q *sqlc.Queries) (int64, error)) (int64, error) {
	var n int64
	err := withWorkspace(ctx, pool, wsID, func(q *sqlc.Queries) error {
		var err error
		n, err = fn(q)
		return err
	})
	return n, err
}
