package repository

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
)

// SQLConsoleRepository 直接对连接池执行原始 SQL。pool 应为控制台专用的隔离连接池；
// ctx 取消（如客户端点击停止/断开）时 pgx 会向服务端发送 CancelRequest 终止正在执行的语句。
type SQLConsoleRepository struct {
	pool    *pgxpool.Pool
	timeout time.Duration
}

func NewSQLConsoleRepository(pool *pgxpool.Pool, timeout time.Duration) *SQLConsoleRepository {
	return &SQLConsoleRepository{pool: pool, timeout: timeout}
}

const oidBool = 16

func (r *SQLConsoleRepository) Exec(ctx context.Context, sql string, maxRows int) (*domain.SQLResult, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	start := time.Now()

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	// 服务端也限制语句耗时，避免客户端超时后查询仍占用连接
	if _, err := tx.Exec(ctx, "SELECT set_config('statement_timeout', $1, true)",
		strconv.FormatInt(r.timeout.Milliseconds(), 10)); err != nil {
		return nil, apperr.Internal(err)
	}

	// 控制台面向超级管理员，需要跨工作空间查看/修改全部数据：事务级绕过 RLS（提交/回滚后自动清除）
	if _, err := tx.Exec(ctx, "SELECT set_config('app.rls_bypass', 'on', true)"); err != nil {
		return nil, apperr.Internal(err)
	}

	// 简单协议：结果以文本格式返回，数值/时间/uuid/jsonb/数组等都与 psql 显示一致
	rows, err := tx.Query(ctx, sql, pgx.QueryExecModeSimpleProtocol)
	if err != nil {
		return nil, sqlError(err)
	}
	defer rows.Close()

	res := &domain.SQLResult{}
	fds := rows.FieldDescriptions()
	isBool := make([]bool, len(fds))
	for i, f := range fds {
		res.Columns = append(res.Columns, f.Name)
		isBool[i] = f.DataTypeOID == oidBool
	}
	for rows.Next() {
		if len(res.Rows) >= maxRows {
			res.Truncated = true
			break
		}
		raw := rows.RawValues()
		row := make([]*string, len(raw))
		for i, b := range raw {
			if b == nil {
				continue
			}
			s := string(b)
			if isBool[i] {
				s = map[string]string{"t": "true", "f": "false"}[s]
			}
			row[i] = &s
		}
		res.Rows = append(res.Rows, row)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, sqlError(err)
	}
	tag := rows.CommandTag()
	res.CommandTag, res.Affected = tag.String(), tag.RowsAffected()
	if err := tx.Commit(ctx); err != nil {
		return nil, sqlError(err)
	}
	res.ElapsedMS = time.Since(start).Milliseconds()
	return res, nil
}

// sqlError 把数据库错误原样回显给超级管理员（便于排错），其余错误按内部错误处理。
func sqlError(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return apperr.BadRequest(pe.Message)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return apperr.BadRequest("执行超时")
	}
	if errors.Is(err, context.Canceled) {
		return apperr.BadRequest("已取消执行")
	}
	return apperr.Internal(err)
}
