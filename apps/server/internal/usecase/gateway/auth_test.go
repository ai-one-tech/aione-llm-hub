package gateway

import (
	"context"
	"testing"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
)

type fakeFinder struct{ k *domain.ApiKey }

func (f fakeFinder) Find(context.Context, string) (*domain.ApiKey, error) {
	if f.k == nil {
		return nil, domain.ErrNotFound
	}
	return f.k, nil
}

func status(err error) int { return apperr.As(err).Status }

func TestAuthenticate(t *testing.T) {
	past := time.Now().Add(-time.Hour)
	ctx := context.Background()
	cases := []struct {
		name string
		key  *domain.ApiKey
		want int
	}{
		{"不存在", nil, 401},
		{"已停用", &domain.ApiKey{Status: domain.StatusDisabled}, 401},
		{"已过期", &domain.ApiKey{Status: domain.StatusActive, ExpireAt: &past}, 401},
		{"有效", &domain.ApiKey{Status: domain.StatusActive}, 0},
	}
	for _, c := range cases {
		_, err := NewAuthenticator(fakeFinder{c.key}, nil).Authenticate(ctx, "gw_x")
		if c.want == 0 && err != nil || c.want != 0 && status(err) != c.want {
			t.Errorf("%s: err=%v", c.name, err)
		}
	}
	if _, err := NewAuthenticator(fakeFinder{}, nil).Authenticate(ctx, ""); status(err) != 401 {
		t.Error("空 Key 应 401")
	}
}

func TestCheckScene(t *testing.T) {
	a := NewAuthenticator(nil, nil)
	k := &domain.ApiKey{SceneWhitelist: []string{"a", "b"}}
	if a.CheckScene(k, "a") != nil {
		t.Error("a 应允许")
	}
	if status(a.CheckScene(k, "c")) != 403 {
		t.Error("c 应 403")
	}
	if a.CheckScene(&domain.ApiKey{}, "any") != nil {
		t.Error("空白名单不限制")
	}
}
