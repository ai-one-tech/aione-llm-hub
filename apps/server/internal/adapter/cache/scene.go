package cache

import (
	"context"
	"errors"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

type sceneKey struct {
	ws   int64
	code string
}

// SceneCache 包装 SceneRepository.LoadRuntime，缓存生效版本快照。
// 同时实现 port.SceneLoader 与 port.SceneInvalidator。
type SceneCache struct {
	repo port.SceneRepository
	c    *TTL[sceneKey, *domain.SceneRuntime]
}

func NewSceneCache(repo port.SceneRepository, ttl time.Duration) *SceneCache {
	return &SceneCache{repo: repo, c: NewTTL[sceneKey, *domain.SceneRuntime](ttl)}
}

func (s *SceneCache) Load(ctx context.Context, ws int64, code string) (*domain.SceneRuntime, error) {
	k := sceneKey{ws, code}
	if v, ok := s.c.Get(k); ok {
		return v, nil
	}
	rt, err := s.repo.LoadRuntime(ctx, ws, code)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, err // 不缓存未命中，避免新建 Scene 后短暂不可见
		}
		return nil, err
	}
	s.c.Set(k, rt)
	return rt, nil
}

// LoadVersion 指定版本的调用用于测试与灰度，版本又可原地修改，直接查库以免读到旧内容。
func (s *SceneCache) LoadVersion(ctx context.Context, ws int64, code string, versionNo int32) (*domain.SceneRuntime, error) {
	return s.repo.LoadVersionRuntime(ctx, ws, code, versionNo)
}

func (s *SceneCache) Invalidate(ws int64, code string) { s.c.Delete(sceneKey{ws, code}) }
func (s *SceneCache) InvalidateAll()                   { s.c.Clear() }
