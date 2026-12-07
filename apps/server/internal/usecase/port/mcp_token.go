package port

import (
	"context"
	"time"

	"aione-llm-hub/server/internal/domain"
)

// McpTokenRepository MCP 令牌存储端口。除 FindByHash / Touch 外，工作空间取自 ctx。
type McpTokenRepository interface {
	List(ctx context.Context) ([]domain.McpToken, error)
	Get(ctx context.Context, id int64) (*domain.McpToken, error)
	Create(ctx context.Context, t *domain.McpToken, hash string) (*domain.McpToken, error)
	SetStatus(ctx context.Context, id int64, status string) error
	Delete(ctx context.Context, id int64) error
	// FindByHash 鉴权：跨工作空间按哈希反查。
	FindByHash(ctx context.Context, hash string) (*domain.McpToken, error)
	Touch(ctx context.Context, id int64, at time.Time) error
}
