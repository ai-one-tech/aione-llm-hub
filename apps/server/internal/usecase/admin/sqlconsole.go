package admin

import (
	"context"
	"log/slog"
	"strings"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

const (
	sqlConsoleMaxRows  = 5000
	sqlConsoleMaxBytes = 100 * 1024
)

// SQLConsoleUsecase SQL 控制台：执行单条 SQL 并返回表格化结果。调用方须保证仅超级管理员可达。
type SQLConsoleUsecase struct{ repo port.SQLConsole }

func NewSQLConsoleUsecase(repo port.SQLConsole) *SQLConsoleUsecase {
	return &SQLConsoleUsecase{repo: repo}
}

func (u *SQLConsoleUsecase) Exec(ctx context.Context, sql string) (*domain.SQLResult, error) {
	sql = strings.TrimSpace(sql)
	if sql == "" {
		return nil, apperr.BadRequest("SQL 不能为空")
	}
	if len(sql) > sqlConsoleMaxBytes {
		return nil, apperr.BadRequest("SQL 过长")
	}
	res, err := u.repo.Exec(ctx, sql, sqlConsoleMaxRows)
	// 控制台可执行任意语句，留痕便于审计
	slog.Warn("sql console exec", "operator", reqctx.Operator(ctx), "ok", err == nil, "sql", truncate(sql, 500))
	return res, err
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
