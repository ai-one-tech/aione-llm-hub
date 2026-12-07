package admin

import (
	"context"
	"strings"
	"testing"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

type fakeMcpRepo struct {
	items map[string]*domain.McpToken // hash -> token
	next  int64
	touch int
}

func (f *fakeMcpRepo) List(context.Context) ([]domain.McpToken, error) {
	var out []domain.McpToken
	for _, t := range f.items {
		out = append(out, *t)
	}
	return out, nil
}
func (f *fakeMcpRepo) Get(_ context.Context, id int64) (*domain.McpToken, error) {
	for _, t := range f.items {
		if t.ID == id {
			c := *t
			return &c, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (f *fakeMcpRepo) Create(_ context.Context, t *domain.McpToken, hash string) (*domain.McpToken, error) {
	f.next++
	c := *t
	c.ID, c.WorkspaceID, c.Status = f.next, 7, domain.StatusActive
	f.items[hash] = &c
	return &c, nil
}
func (f *fakeMcpRepo) SetStatus(_ context.Context, id int64, s string) error {
	for _, t := range f.items {
		if t.ID == id {
			t.Status = s
			return nil
		}
	}
	return domain.ErrNotFound
}
func (f *fakeMcpRepo) Delete(_ context.Context, id int64) error {
	for h, t := range f.items {
		if t.ID == id {
			delete(f.items, h)
			return nil
		}
	}
	return domain.ErrNotFound
}
func (f *fakeMcpRepo) FindByHash(_ context.Context, h string) (*domain.McpToken, error) {
	if t, ok := f.items[h]; ok {
		c := *t
		return &c, nil
	}
	return nil, domain.ErrNotFound
}
func (f *fakeMcpRepo) Touch(_ context.Context, id int64, at time.Time) error {
	f.touch++
	return nil
}

type mcpWs struct {
	port.WorkspaceRepository
	deleted bool
}

func (w *mcpWs) Get(_ context.Context, id int64) (*domain.Workspace, error) {
	if w.deleted {
		return nil, domain.ErrNotFound
	}
	return &domain.Workspace{ID: id}, nil
}

type mcpMembers struct {
	port.MembershipRepository
	member bool
}

func (m *mcpMembers) IsMember(context.Context, int64, int64) (bool, error) { return m.member, nil }

type mcpEnv struct {
	uc    *McpTokenUsecase
	repo  *fakeMcpRepo
	users *fakeUsers
	ws    *mcpWs
	mem   *mcpMembers
	user  *domain.AdminUser
}

func newMcpEnv(t *testing.T) *mcpEnv {
	t.Helper()
	users := newFakeUsers()
	u, err := users.Create(context.Background(), "alice", "Alice", "h", "t", false)
	if err != nil {
		t.Fatal(err)
	}
	repo := &fakeMcpRepo{items: map[string]*domain.McpToken{}}
	ws, mem := &mcpWs{}, &mcpMembers{member: true}
	return &mcpEnv{
		uc:   NewMcpTokenUsecase(repo, users, ws, NewMembershipUsecase(mem, users, ws)),
		repo: repo, users: users, ws: ws, mem: mem, user: u,
	}
}

func wantStatus(t *testing.T, err error, code int) {
	t.Helper()
	if err == nil || apperr.As(err).Status != code {
		t.Fatalf("want status %d, got %v", code, err)
	}
}

func TestMcpTokenCreateAndAuthenticate(t *testing.T) {
	e := newMcpEnv(t)
	ctx := reqctx.WithOperator(context.Background(), "alice")
	tok, raw, err := e.uc.Create(ctx, e.user.ID, "ci", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(raw, domain.McpTokenPrefix) || !strings.HasPrefix(raw, tok.TokenPrefix) {
		t.Fatalf("bad token %q prefix %q", raw, tok.TokenPrefix)
	}
	for h := range e.repo.items { // 库内只有哈希，不含明文
		if strings.Contains(h, raw) || h == raw {
			t.Fatal("plaintext stored")
		}
	}
	p, err := e.uc.Authenticate(ctx, raw)
	if err != nil || p.User.ID != e.user.ID || p.Token.WorkspaceID != 7 {
		t.Fatalf("auth: %+v %v", p, err)
	}
	if e.repo.touch != 1 {
		t.Fatalf("touch=%d", e.repo.touch)
	}
}

func TestMcpTokenAuthenticateDenials(t *testing.T) {
	ctx := context.Background()
	e := newMcpEnv(t)
	_, raw, _ := e.uc.Create(ctx, e.user.ID, "ci", nil)

	for name, bad := range map[string]string{"empty": "", "gw key": "gw_abc", "unknown": "mcp_deadbeef"} {
		if _, err := e.uc.Authenticate(ctx, bad); err == nil || apperr.As(err).Status != 401 {
			t.Fatalf("%s: %v", name, err)
		}
	}

	_ = e.repo.SetStatus(ctx, 1, domain.StatusDisabled)
	_, err := e.uc.Authenticate(ctx, raw)
	wantStatus(t, err, 401)
	_ = e.repo.SetStatus(ctx, 1, domain.StatusActive)

	past := time.Now().Add(-time.Hour)
	for _, tk := range e.repo.items {
		tk.ExpireAt = &past
	}
	_, err = e.uc.Authenticate(ctx, raw)
	wantStatus(t, err, 401)
	for _, tk := range e.repo.items {
		tk.ExpireAt = nil
	}

	_ = e.users.SetStatus(ctx, e.user.ID, domain.StatusDisabled)
	_, err = e.uc.Authenticate(ctx, raw)
	wantStatus(t, err, 401)
	_ = e.users.SetStatus(ctx, e.user.ID, domain.StatusActive)

	e.mem.member = false
	_, err = e.uc.Authenticate(ctx, raw)
	wantStatus(t, err, 401)
	e.mem.member = true

	e.ws.deleted = true
	_, err = e.uc.Authenticate(ctx, raw)
	wantStatus(t, err, 401)
	e.ws.deleted = false

	if _, err = e.uc.Authenticate(ctx, raw); err != nil {
		t.Fatalf("restored should pass: %v", err)
	}
}

func TestMcpTokenCreateValidation(t *testing.T) {
	e := newMcpEnv(t)
	ctx := context.Background()
	_, _, err := e.uc.Create(ctx, e.user.ID, "  ", nil)
	wantStatus(t, err, 400)
	past := time.Now().Add(-time.Minute)
	_, _, err = e.uc.Create(ctx, e.user.ID, "x", &past)
	wantStatus(t, err, 400)
	wantStatus(t, e.uc.SetStatus(ctx, 1, "bogus"), 400)
	wantStatus(t, e.uc.Delete(ctx, 99), 404)
}

func TestMcpTokenReveal(t *testing.T) {
	e := newMcpEnv(t)
	e.uc.SetSealKey("session-secret")
	ctx := context.Background()
	tok, raw, err := e.uc.Create(ctx, e.user.ID, "ci", nil)
	if err != nil {
		t.Fatal(err)
	}
	for h, st := range e.repo.items { // 库内既无明文也不等于明文
		if st.Enc == "" || strings.Contains(st.Enc, raw) || strings.Contains(h, raw) {
			t.Fatalf("应只存密文: enc=%q", st.Enc)
		}
	}

	got, err := e.uc.Reveal(ctx, e.user.ID, false, tok.ID) // 所属用户
	if err != nil || got != raw {
		t.Fatalf("本人查看: %q %v", got, err)
	}
	if _, err := e.uc.Authenticate(ctx, got); err != nil { // 取回的值可通过鉴权
		t.Fatalf("取回的令牌应可鉴权: %v", err)
	}
	if got, err = e.uc.Reveal(ctx, 999, true, tok.ID); err != nil || got != raw { // 超级管理员
		t.Fatalf("超管查看: %q %v", got, err)
	}
	_, err = e.uc.Reveal(ctx, 999, false, tok.ID) // 同空间其他管理员
	wantStatus(t, err, 403)
	_, err = e.uc.Reveal(ctx, e.user.ID, false, 12345)
	wantStatus(t, err, 404)

	e.uc.SetSealKey("rotated-secret") // 加密密钥变更：给明确错误而不是乱码
	_, err = e.uc.Reveal(ctx, e.user.ID, false, tok.ID)
	wantStatus(t, err, 400)
	if !strings.Contains(err.Error(), "无法解密") {
		t.Fatalf("文案: %v", err)
	}
	if _, err := e.uc.Authenticate(ctx, raw); err != nil { // 鉴权不依赖密文
		t.Fatalf("密钥变更不应影响鉴权: %v", err)
	}
}

func TestMcpTokenRevealLegacyToken(t *testing.T) {
	e := newMcpEnv(t) // 未注入加密密钥：等价于升级前创建、无密文的令牌
	ctx := context.Background()
	tok, _, _ := e.uc.Create(ctx, e.user.ID, "old", nil)
	e.uc.SetSealKey("k")
	_, err := e.uc.Reveal(ctx, e.user.ID, false, tok.ID)
	wantStatus(t, err, 400)
	if !strings.Contains(err.Error(), "旧版本") {
		t.Fatalf("文案: %v", err)
	}
}
