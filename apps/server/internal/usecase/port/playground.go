package port

import (
	"context"

	"aione-llm-hub/server/internal/domain"
)

// PlaygroundRepository 场景测试会话存储端口。工作空间取自 ctx；owner 为创建人，
// 所有读写都按 owner 过滤，他人的会话一律表现为不存在（domain.ErrNotFound）。
type PlaygroundRepository interface {
	List(ctx context.Context, owner string, limit, offset int) ([]domain.PlaygroundSession, int64, error)
	Get(ctx context.Context, owner string, id int64) (*domain.PlaygroundSession, []domain.PlaygroundMessage, error)
	Create(ctx context.Context, s *domain.PlaygroundSession) (*domain.PlaygroundSession, error)
	Rename(ctx context.Context, owner string, id int64, title string) (*domain.PlaygroundSession, error)
	// Append 同一事务内同步会话的 Key/场景/模式/选项、刷新更新时间并追加消息。
	Append(ctx context.Context, owner string, id int64, s *domain.PlaygroundSession, msgs []domain.PlaygroundMessage) (*domain.PlaygroundSession, []domain.PlaygroundMessage, error)
	Delete(ctx context.Context, owner string, id int64) error
}
