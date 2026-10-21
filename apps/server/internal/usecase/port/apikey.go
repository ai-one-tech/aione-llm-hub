package port

import (
	"context"
	"time"

	"aione-llm-hub/server/internal/domain"
)

// ApiKeyRepository API Key 存储端口。除 FindByValue / TouchLastUsed 外，工作空间取自 ctx。
type ApiKeyRepository interface {
	List(ctx context.Context) ([]domain.ApiKey, error)
	Get(ctx context.Context, id int64) (*domain.ApiKey, error)
	Create(ctx context.Context, k *domain.ApiKey) (*domain.ApiKey, error)
	Update(ctx context.Context, id int64, name string, expireAt *time.Time, whitelist []string) (*domain.ApiKey, error)
	SetStatus(ctx context.Context, id int64, status string) error
	Delete(ctx context.Context, id int64) error

	// FindByValue 网关鉴权：跨工作空间按 Key 值反查。
	FindByValue(ctx context.Context, key string) (*domain.ApiKey, error)
	// TouchLastUsed 批量更新最近使用时间。
	TouchLastUsed(ctx context.Context, ids []int64, at time.Time) error
}

// ApiKeyFinder 网关使用的 Key 查询入口（通常为带缓存的实现）。
type ApiKeyFinder interface {
	Find(ctx context.Context, key string) (*domain.ApiKey, error)
}

// ApiKeyInvalidator 使 Key 缓存失效（停用、删除、修改时调用）。
type ApiKeyInvalidator interface {
	InvalidateKey(key string)
}

// LastUsedRecorder 记录 Key 最近使用，不得阻塞调用热路径。
type LastUsedRecorder interface {
	Touch(id int64)
}
