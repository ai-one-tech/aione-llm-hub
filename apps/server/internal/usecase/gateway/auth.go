// Package gateway 调用入口用例：Key 校验 → Scene → 渲染 → 调用 → 记录。
package gateway

import (
	"context"
	"errors"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/port"
)

// Authenticator 调用方鉴权：校验 API Key 并判断场景白名单。
type Authenticator struct {
	keys     port.ApiKeyFinder
	lastUsed port.LastUsedRecorder
	now      func() time.Time
}

func NewAuthenticator(keys port.ApiKeyFinder, lastUsed port.LastUsedRecorder) *Authenticator {
	return &Authenticator{keys: keys, lastUsed: lastUsed, now: time.Now}
}

// Authenticate 无效/停用/过期/已删除均返回 401（不区分原因）。
func (a *Authenticator) Authenticate(ctx context.Context, rawKey string) (*domain.ApiKey, error) {
	if rawKey == "" {
		return nil, apperr.Unauthorized("缺少或无效的 API Key")
	}
	k, err := a.keys.Find(ctx, rawKey)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, apperr.Unauthorized("缺少或无效的 API Key")
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if !k.Usable(a.now()) {
		return nil, apperr.Unauthorized("缺少或无效的 API Key")
	}
	if a.lastUsed != nil {
		a.lastUsed.Touch(k.ID)
	}
	return k, nil
}

// CheckScene 校验场景白名单，不在名单内返回 403。
func (a *Authenticator) CheckScene(k *domain.ApiKey, sceneCode string) error {
	if !k.AllowsScene(sceneCode) {
		return apperr.Forbidden("该 API Key 无权调用此场景")
	}
	return nil
}
