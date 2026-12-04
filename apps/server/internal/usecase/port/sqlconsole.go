package port

import (
	"context"

	"aione-llm-hub/server/internal/domain"
)

// SQLConsole 在数据库上执行任意单条 SQL（仅供超级管理员的 SQL 控制台使用）。
type SQLConsole interface {
	// Exec 在单个事务内执行：成功提交，失败回滚；超时与行数上限由调用方给定。
	Exec(ctx context.Context, sql string, maxRows int) (*domain.SQLResult, error)
}
