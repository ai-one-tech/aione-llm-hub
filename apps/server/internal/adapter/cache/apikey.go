package cache

import (
	"context"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

// ApiKeyCache 缓存按 Key 值的查询结果；未命中不缓存，停用/删除时主动失效。
// 同时实现 port.ApiKeyFinder 与 port.ApiKeyInvalidator。
type ApiKeyCache struct {
	repo port.ApiKeyRepository
	c    *TTL[string, *domain.ApiKey]
}

func NewApiKeyCache(repo port.ApiKeyRepository, ttl time.Duration) *ApiKeyCache {
	return &ApiKeyCache{repo: repo, c: NewTTL[string, *domain.ApiKey](ttl)}
}

func (a *ApiKeyCache) Find(ctx context.Context, key string) (*domain.ApiKey, error) {
	if k, ok := a.c.Get(key); ok {
		return k, nil
	}
	k, err := a.repo.FindByValue(ctx, key)
	if err != nil {
		return nil, err
	}
	a.c.Set(key, k)
	return k, nil
}

func (a *ApiKeyCache) InvalidateKey(key string) { a.c.Delete(key) }
