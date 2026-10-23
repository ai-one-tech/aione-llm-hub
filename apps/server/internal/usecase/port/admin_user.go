package port

import (
	"context"

	"aione-llm-hub/server/internal/domain"
)

// AdminUserRepository 管理端用户存储端口（平台级，无 RLS）。
type AdminUserRepository interface {
	List(ctx context.Context) ([]domain.AdminUser, error)
	Get(ctx context.Context, id int64) (*domain.AdminUser, error)
	GetByUsername(ctx context.Context, username string) (*domain.AdminUser, error)
	Count(ctx context.Context) (int64, error)
	CountActive(ctx context.Context) (int64, error)
	Create(ctx context.Context, username, displayName, passwordHash, createdBy string, isSuper bool) (*domain.AdminUser, error)
	Update(ctx context.Context, id int64, displayName string) (*domain.AdminUser, error)
	SetPassword(ctx context.Context, id int64, passwordHash string) error
	SetStatus(ctx context.Context, id int64, status string) error
	Delete(ctx context.Context, id int64) error
	TouchLogin(ctx context.Context, id int64) error
}
