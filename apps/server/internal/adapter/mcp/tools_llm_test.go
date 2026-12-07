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

type llmProviderRepo struct {
	port.ProviderRepository
	items map[int64]*domain.Provider
	next  int64
}

func (r *llmProviderRepo) List(context.Context) ([]domain.Provider, error) {
	out := []domain.Provider{}
	for _, p := range r.items {
		out = append(out, *p)
	}
	return out, nil
}

func (r *llmProviderRepo) Get(_ context.Context, id int64) (*domain.Provider, error) {
	if p, ok := r.items[id]; ok {
		c := *p
		return &c, nil
	}
	return nil, domain.ErrNotFound
}

func (r *llmProviderRepo) Create(_ context.Context, p *domain.Provider) (*domain.Provider, error) {
	r.next++
	c := *p
	c.ID, c.Status, c.CreatedAt = r.next, domain.StatusActive, time.Now()
	r.items[c.ID] = &c
	return &c, nil
}

func (r *llmProviderRepo) Update(_ context.Context, id int64, name, baseURL, credential string) (*domain.Provider, error) {
	p, ok := r.items[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	p.Name, p.BaseURL = name, baseURL
	if credential != "" {
		p.Credential = credential
	}
	c := *p
	return &c, nil
}

type llmModelRepo struct {
	port.ModelRepository
	items map[int64]*domain.Model
	next  int64
}

func (r *llmModelRepo) List(_ context.Context, pid *int64) ([]domain.Model, error) {
	out := []domain.Model{}
	for _, m := range r.items {
		if pid == nil || *pid == m.ProviderID {
			out = append(out, *m)
		}
	}
	return out, nil
}

func (r *llmModelRepo) Create(_ context.Context, m *domain.Model) (*domain.Model, error) {
	r.next++
	c := *m
	c.ID, c.Status = r.next, domain.StatusActive
	r.items[c.ID] = &c
	return &c, nil
}

func llmSetup() (Deps, context.Context) {
	pu := admin.NewProviderUsecase(&llmProviderRepo{items: map[int64]*domain.Provider{}}, &llmModelRepo{items: map[int64]*domain.Model{}}, nil)
	return Deps{Provider: pu}, context.Background()
}

func llmCall(t *testing.T, tools []Tool, name string, in string) (any, error) {
	t.Helper()
	for _, tl := range tools {
		if tl.Name == name {
			return tl.Handler(context.Background(), &admin.McpPrincipal{}, json.RawMessage(in))
		}
	}
	t.Fatalf("工具不存在: %s", name)
	return nil, nil
}

func TestLlmProviderNeverLeaksCredential(t *testing.T) {
	d, _ := llmSetup()
	tools := llmTools(d)
	const secretVal = "sk-super-secret-credential-123456"
	created, err := llmCall(t, tools, "provider_create", `{"name":"p1","type":"openai_compatible","baseUrl":"https://api.example.com/","credential":"`+secretVal+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := llmCall(t, tools, "provider_get", `{"id":1}`)
	if err != nil {
		t.Fatal(err)
	}
	list, err := llmCall(t, tools, "provider_list", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	upd, err := llmCall(t, tools, "provider_update", `{"id":1,"name":"p1b","baseUrl":"https://b.example.com","credential":"`+secretVal+`-new"}`)
	if err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]any{"create": created, "get": got, "list": list, "update": upd} {
		b, _ := json.Marshal(v)
		s := string(b)
		if strings.Contains(s, "secret-credential") || strings.Contains(strings.ToLower(s), `"credential"`) {
			t.Fatalf("%s 输出泄露凭证: %s", name, s)
		}
		if !strings.Contains(s, `"credentialConfigured":true`) {
			t.Fatalf("%s 缺少 credentialConfigured: %s", name, s)
		}
	}
}

func TestLlmProviderUpdateEmptyCredentialKeeps(t *testing.T) {
	d, _ := llmSetup()
	tools := llmTools(d)
	_, _ = llmCall(t, tools, "provider_create", `{"name":"p1","type":"anthropic","baseUrl":"https://a.example.com","credential":"k1"}`)
	out, err := llmCall(t, tools, "provider_update", `{"id":1,"name":"p2","baseUrl":"https://a.example.com"}`)
	if err != nil {
		t.Fatal(err)
	}
	if !out.(llmProviderView).CredentialConfigured {
		t.Fatal("credential 留空应保持原凭证")
	}
}

func TestLlmModelCreateAndList(t *testing.T) {
	d, _ := llmSetup()
	tools := llmTools(d)
	_, _ = llmCall(t, tools, "provider_create", `{"name":"p1","type":"openai_compatible","baseUrl":"https://a.example.com"}`)
	out, err := llmCall(t, tools, "model_create", `{"providerId":1,"name":"M","modelId":"gpt-x","contextLength":1000,"pricing":{"input":1.5,"output":3}}`)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(out)
	if !strings.Contains(string(b), `"providerId":1`) || !strings.Contains(string(b), `"input":1.5`) {
		t.Fatalf("输出: %s", b)
	}
	l, err := llmCall(t, tools, "model_list", `{"providerId":2}`)
	if err != nil || len(l.([]llmModelView)) != 0 {
		t.Fatalf("providerId 过滤: %v %v", l, err)
	}
	// 非法单价
	if _, err := llmCall(t, tools, "model_create", `{"providerId":1,"name":"M","modelId":"y","pricing":{"input":-1,"output":0}}`); apperr.As(err).Status != 400 {
		t.Fatalf("期望 400: %v", err)
	}
}

func TestLlmBadArgsReturn400(t *testing.T) {
	d, _ := llmSetup()
	tools := llmTools(d)
	for name, in := range map[string]string{
		"provider_get":    `{"id":"abc"}`,
		"provider_create": `{"name":123}`,
		"model_create":    `{"providerId":"x"}`,
		"model_list":      `{"providerId":"x"}`,
	} {
		_, err := llmCall(t, tools, name, in)
		if err == nil || apperr.As(err).Status != 400 {
			t.Fatalf("%s 期望 400，得到 %v", name, err)
		}
	}
}

func TestLlmToolsHaveSchemas(t *testing.T) {
	names := map[string]bool{}
	for _, tl := range llmTools(Deps{}) {
		names[tl.Name] = true
		if tl.Description == "" || tl.InputSchema == nil {
			t.Fatalf("%s 缺少描述或 schema", tl.Name)
		}
	}
	if len(names) != 13 {
		t.Fatalf("工具数 %d", len(names))
	}
}
