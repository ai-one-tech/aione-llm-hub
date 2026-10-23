package admin

import (
	"context"
	"strings"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/pkg/secret"
	"aione-llm-hub/server/internal/usecase/port"
)

// ApiKeyUsecase API Key 管理用例（工作空间取自 ctx）。
type ApiKeyUsecase struct {
	repo   port.ApiKeyRepository
	cache  port.ApiKeyInvalidator
	scenes sceneLister
	now    func() time.Time
}

// sceneLister 校验白名单场景是否存在（工作空间取自 ctx）。
type sceneLister interface {
	List(ctx context.Context) ([]domain.Scene, error)
}

// SetSceneLister 注入场景查询；未注入时不校验场景是否存在。
func (u *ApiKeyUsecase) SetSceneLister(l sceneLister) { u.scenes = l }

// checkScenes 白名单只能选当前工作空间已有的场景；Key 已持有的历史场景允许保留，以便清理。
func (u *ApiKeyUsecase) checkScenes(ctx context.Context, codes, keep []string) error {
	if u.scenes == nil || len(codes) == 0 {
		return nil
	}
	scenes, err := u.scenes.List(ctx)
	if err != nil {
		return apperr.Internal(err)
	}
	ok := map[string]bool{}
	for _, s := range scenes {
		ok[s.Code] = true
	}
	for _, s := range keep {
		ok[s] = true
	}
	for _, c := range codes {
		if !ok[c] {
			return apperr.BadRequest("场景不存在：" + c)
		}
	}
	return nil
}

func NewApiKeyUsecase(repo port.ApiKeyRepository, cache port.ApiKeyInvalidator) *ApiKeyUsecase {
	return &ApiKeyUsecase{repo: repo, cache: cache, now: time.Now}
}

func cleanWhitelist(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func (u *ApiKeyUsecase) List(ctx context.Context) ([]domain.ApiKey, error) {
	items, err := u.repo.List(ctx)
	return items, mapRepoErr(err, "", "")
}

func (u *ApiKeyUsecase) Get(ctx context.Context, id int64) (*domain.ApiKey, error) {
	k, err := u.repo.Get(ctx, id)
	return k, mapRepoErr(err, "API Key 不存在", "")
}

func (u *ApiKeyUsecase) Create(ctx context.Context, name string, expireAt *time.Time, whitelist []string) (*domain.ApiKey, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, apperr.BadRequest("name 不能为空")
	}
	if expireAt != nil && !expireAt.After(u.now()) {
		return nil, apperr.BadRequest("过期时间必须晚于当前时间")
	}
	whitelist = cleanWhitelist(whitelist)
	if err := u.checkScenes(ctx, whitelist, nil); err != nil {
		return nil, err
	}
	raw, err := secret.RandomHex(24)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	k, err := u.repo.Create(ctx, &domain.ApiKey{
		Name: name, Key: domain.ApiKeyPrefix + raw, ExpireAt: expireAt,
		SceneWhitelist: whitelist, CreatedBy: reqctx.Operator(ctx),
	})
	return k, mapRepoErr(err, "", "API Key 冲突，请重试")
}

func (u *ApiKeyUsecase) Update(ctx context.Context, id int64, name string, expireAt *time.Time, whitelist []string) (*domain.ApiKey, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, apperr.BadRequest("name 不能为空")
	}
	whitelist = cleanWhitelist(whitelist)
	cur, err := u.repo.Get(ctx, id)
	if err != nil {
		return nil, mapRepoErr(err, "API Key 不存在", "")
	}
	if err := u.checkScenes(ctx, whitelist, cur.SceneWhitelist); err != nil {
		return nil, err
	}
	k, err := u.repo.Update(ctx, id, name, expireAt, whitelist)
	if err != nil {
		return nil, mapRepoErr(err, "API Key 不存在", "")
	}
	u.cache.InvalidateKey(k.Key)
	return k, nil
}

func (u *ApiKeyUsecase) SetStatus(ctx context.Context, id int64, status string) error {
	if status != domain.StatusActive && status != domain.StatusDisabled {
		return apperr.BadRequest("status 仅支持 active / disabled")
	}
	k, err := u.repo.Get(ctx, id)
	if err != nil {
		return mapRepoErr(err, "API Key 不存在", "")
	}
	if err := u.repo.SetStatus(ctx, id, status); err != nil {
		return mapRepoErr(err, "API Key 不存在", "")
	}
	u.cache.InvalidateKey(k.Key)
	return nil
}

func (u *ApiKeyUsecase) Delete(ctx context.Context, id int64) error {
	k, err := u.repo.Get(ctx, id)
	if err != nil {
		return mapRepoErr(err, "API Key 不存在", "")
	}
	if err := u.repo.Delete(ctx, id); err != nil {
		return mapRepoErr(err, "API Key 不存在", "")
	}
	u.cache.InvalidateKey(k.Key)
	return nil
}
