package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"aione-llm-hub/server/internal/usecase/port"
)

// MinServerVersionNum 要求的 PostgreSQL 最低版本（13），与部署文档「版本 > 12」一致。
const MinServerVersionNum = 130000

// ProbeResult 对目标数据库的只读检测结果（定义在 port 包，供用例层使用）。
type ProbeResult = port.DBProbeResult

// Probe 用一次性连接做只读检测（连接 5 秒、整体 10 秒超时），不影响连接池。
func Probe(ctx context.Context, dsn string) ProbeResult {
	var r ProbeResult
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		r.ConnectErr = fmt.Errorf("连接串无法解析: %w", err)
		return r
	}
	cfg.ConnectTimeout = 5 * time.Second
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		r.ConnectErr = err
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "3D000" {
			r.DatabaseMissing = true
		}
		return r
	}
	defer conn.Close(context.Background())
	if err := conn.Ping(ctx); err != nil {
		r.ConnectErr = err
		return r
	}
	r.Connected = true

	if err := conn.QueryRow(ctx, `SELECT current_setting('server_version_num')::int,
		       r.rolsuper, r.rolbypassrls,
		       COALESCE(has_schema_privilege(current_user, current_schema(), 'CREATE'), false),
		       to_regclass('admin_user') IS NOT NULL,
		       to_regclass('schema_migrations') IS NOT NULL
		FROM pg_roles r WHERE r.rolname = current_user`).
		Scan(&r.ServerVersionNum, &r.IsSuperuser, &r.BypassRLS, &r.CanCreate, &r.AdminTableExists, &r.MigrationTable); err != nil {
		r.Connected = false
		r.ConnectErr = fmt.Errorf("读取数据库状态失败: %w", err)
		return r
	}
	if r.AdminTableExists {
		if err := conn.QueryRow(ctx, `SELECT count(*) FROM admin_user`).Scan(&r.AdminCount); err != nil {
			// 有表但不可读：按已有数据处理，避免误判为空库
			r.AdminCount = 1
		}
	}
	if r.MigrationTable {
		_ = conn.QueryRow(ctx, `SELECT version, dirty FROM schema_migrations LIMIT 1`).
			Scan(&r.MigrationVersion, &r.MigrationDirty)
	}
	return r
}
