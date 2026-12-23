package port

import (
	"context"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/audit"
)

// AuditRecorder 以独立事务写入一条审计记录，用于不伴随数据库写入的事件（登录失败、SQL 控制台等）。
type AuditRecorder interface {
	Record(ctx context.Context, e audit.Entry) error
}

// AuditRepository 审计日志仓储。
type AuditRepository interface {
	AuditRecorder
	List(ctx context.Context, f domain.AuditFilter, page, pageSize int) ([]domain.AuditLog, int64, error)
	Get(ctx context.Context, id int64) (*domain.AuditLog, error)
	// Purge 删除 before 之前的记录，返回删除条数。
	Purge(ctx context.Context, before time.Time) (int64, error)
}
