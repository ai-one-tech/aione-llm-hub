package domain

import "time"

const ApiKeyPrefix = "gw_"

// ApiKey 调用端凭证，绑定工作空间。
type ApiKey struct {
	ID             int64
	WorkspaceID    int64
	Name           string
	Key            string
	Status         string
	ExpireAt       *time.Time
	SceneWhitelist []string
	LastUsedAt     *time.Time
	CreatedBy      string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Usable 是否启用且未过期。
func (k *ApiKey) Usable(now time.Time) bool {
	if k.Status != StatusActive {
		return false
	}
	return k.ExpireAt == nil || now.Before(*k.ExpireAt)
}

// AllowsScene 白名单为空表示不限制。
func (k *ApiKey) AllowsScene(code string) bool {
	if len(k.SceneWhitelist) == 0 {
		return true
	}
	for _, s := range k.SceneWhitelist {
		if s == code {
			return true
		}
	}
	return false
}
