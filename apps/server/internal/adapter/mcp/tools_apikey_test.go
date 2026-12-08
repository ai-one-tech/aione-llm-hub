package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/admin"
	"aione-llm-hub/server/internal/usecase/port"
)

type akRepo struct {
	port.ApiKeyRepository
	items map[int64]*domain.ApiKey
	next  int64
}

func (r *akRepo) List(context.Context) ([]domain.ApiKey, error) {
	out := []domain.ApiKey{}
	for _, k := range r.items {
		out = append(out, *k)
	}
	return out, nil
}

func (r *akRepo) Get(_ context.Context, id int64) (*domain.ApiKey, error) {
	if k, ok := r.items[id]; ok {
		c := *k
		return &c, nil
	}
	return nil, domain.ErrNotFound
}

func (r *akRepo) Create(_ context.Context, k *domain.ApiKey) (*domain.ApiKey, error) {
	r.next++
	c := *k
	c.ID, c.Status, c.CreatedAt = r.next, domain.StatusActive, time.Now()
	r.items[c.ID] = &c
	return &c, nil
}

func (r *akRepo) Update(_ context.Context, id int64, name string, exp *time.Time, wl []string) (*domain.ApiKey, error) {
	k, ok := r.items[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	k.Name, k.ExpireAt, k.SceneWhitelist = name, exp, wl
	c := *k
	return &c, nil
}

func (r *akRepo) SetStatus(_ context.Context, id int64, st string) error {
	k, ok := r.items[id]
	if !ok {
		return domain.ErrNotFound
	}
	k.Status = st
	return nil
}

type akInval struct{}

func (akInval) InvalidateKey(string) {}

func akDeps() Deps {
	return Deps{ApiKey: admin.NewApiKeyUsecase(&akRepo{items: map[int64]*domain.ApiKey{}}, akInval{})}
}

func akRun(t *testing.T, tools []Tool, name, in string) (any, error) {
	t.Helper()
	return clTool(t, tools, name).Handler(context.Background(), &admin.McpPrincipal{}, json.RawMessage(in))
}

func TestApiKeyAkCreateReturnsKeyOnce(t *testing.T) {
	tools := apiKeyTools(akDeps())
	created, err := akRun(t, tools, "api_key_create", `{"name":"k1"}`)
	if err != nil {
		t.Fatal(err)
	}
	full := created.(akCreated).Key
	if !strings.HasPrefix(full, domain.ApiKeyPrefix) {
		t.Fatalf("key: %q", full)
	}
	cb, _ := json.Marshal(created)
	if !strings.Contains(string(cb), full) || !strings.Contains(string(cb), `"keyMasked"`) {
		t.Fatalf("创建结果应含完整 key 与 keyMasked: %s", cb)
	}
	got, _ := akRun(t, tools, "api_key_get", `{"id":1}`)
	list, _ := akRun(t, tools, "api_key_list", `{}`)
	upd, err := akRun(t, tools, "api_key_update", `{"id":1,"name":"k2","sceneWhitelist":[]}`)
	if err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]any{"get": got, "list": list, "update": upd} {
		b, _ := json.Marshal(v)
		s := string(b)
		if strings.Contains(s, full) || strings.Contains(s, `"key":`) || !strings.Contains(s, `"keyMasked"`) {
			t.Fatalf("%s 泄露完整 key 或缺少脱敏值: %s", name, s)
		}
	}
}

func TestApiKeyAkStatusDeleteAndErrors(t *testing.T) {
	tools := apiKeyTools(akDeps())
	_, _ = akRun(t, tools, "api_key_create", `{"name":"k1"}`)
	if _, err := akRun(t, tools, "api_key_set_status", `{"id":1,"status":"disabled"}`); err != nil {
		t.Fatal(err)
	}
	g, _ := akRun(t, tools, "api_key_get", `{"id":1}`)
	if g.(akView).Status != domain.StatusDisabled {
		t.Fatal("状态未更新")
	}
	if _, err := akRun(t, tools, "api_key_set_status", `{"id":1,"status":"bogus"}`); apperr.As(err).Status != 400 {
		t.Fatalf("期望 400: %v", err)
	}
	if _, err := akRun(t, tools, "api_key_delete", `{"id":99}`); apperr.As(err).Status != 404 {
		t.Fatalf("期望 404: %v", err)
	}
	for name, in := range map[string]string{
		"api_key_get":    `{"id":"x"}`,
		"api_key_create": `{"name":1}`,
		"api_key_update": `{"id":1,"name":"a","expireAt":"bad"}`,
	} {
		if _, err := akRun(t, tools, name, in); err == nil || apperr.As(err).Status != 400 {
			t.Fatalf("%s 期望 400: %v", name, err)
		}
	}
}

func TestApiKeyListFiltersAndPaging(t *testing.T) {
	tools := apiKeyTools(akDeps())
	for _, c := range []string{`{"name":"prod-key"}`, `{"name":"staging-key"}`, `{"name":"prod-backup"}`} {
		if _, err := akRun(t, tools, "api_key_create", c); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := akRun(t, tools, "api_key_set_status", `{"id":2,"status":"disabled"}`); err != nil {
		t.Fatal(err)
	}

	out, err := akRun(t, tools, "api_key_list", `{"keyword":"PROD"}`)
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	if m["total"].(int) != 2 {
		t.Fatalf("keyword 过滤异常: %v", m)
	}
	out, _ = akRun(t, tools, "api_key_list", `{"status":"disabled"}`)
	if out.(map[string]any)["total"].(int) != 1 {
		t.Fatalf("status 过滤异常: %v", out)
	}
	out, _ = akRun(t, tools, "api_key_list", `{"page":2,"pageSize":2}`)
	m = out.(map[string]any)
	if m["total"].(int) != 3 || len(m["items"].([]akView)) != 1 {
		t.Fatalf("分页异常: %v", m)
	}
}
