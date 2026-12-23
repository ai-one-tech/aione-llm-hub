package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"aione-llm-hub/server/internal/adapter/mcp"
	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/pkg/session"
	"aione-llm-hub/server/internal/usecase/admin"
	"aione-llm-hub/server/internal/usecase/port"
)

type mhUsers struct {
	port.AdminUserRepository
	byID map[int64]*domain.AdminUser
}

func (f *mhUsers) Get(_ context.Context, id int64) (*domain.AdminUser, error) {
	if u, ok := f.byID[id]; ok {
		c := *u
		return &c, nil
	}
	return nil, domain.ErrNotFound
}
func (f *mhUsers) GetByUsername(_ context.Context, n string) (*domain.AdminUser, error) {
	for _, u := range f.byID {
		if u.Username == n {
			c := *u
			return &c, nil
		}
	}
	return nil, domain.ErrNotFound
}

type mhWs struct{ port.WorkspaceRepository }

func (mhWs) Get(_ context.Context, id int64) (*domain.Workspace, error) {
	if id == 7 {
		return &domain.Workspace{ID: id, Code: "w7"}, nil
	}
	return nil, domain.ErrNotFound
}

// 成员关系：userID -> 角色（空串表示非成员）
type mhMembers struct {
	port.MembershipRepository
	port.InvitationRepository
	roles map[int64]string
}

func (m *mhMembers) IsMember(_ context.Context, _, uid int64) (bool, error) {
	return m.roles[uid] != "", nil
}
func (m *mhMembers) MemberRole(_ context.Context, _, uid int64) (string, error) {
	if r := m.roles[uid]; r != "" {
		return r, nil
	}
	return "", domain.ErrNotFound
}

type mhTokens struct {
	items map[string]*domain.McpToken
	next  int64
}

func (f *mhTokens) ws(ctx context.Context) int64 { id, _ := reqctx.WorkspaceID(ctx); return id }
func (f *mhTokens) List(ctx context.Context) ([]domain.McpToken, error) {
	var out []domain.McpToken
	for _, t := range f.items {
		if t.WorkspaceID == f.ws(ctx) {
			out = append(out, *t)
		}
	}
	return out, nil
}
func (f *mhTokens) Get(ctx context.Context, id int64) (*domain.McpToken, error) {
	for _, t := range f.items {
		if t.ID == id && t.WorkspaceID == f.ws(ctx) {
			c := *t
			return &c, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (f *mhTokens) Create(ctx context.Context, t *domain.McpToken, hash string) (*domain.McpToken, error) {
	f.next++
	c := *t
	c.ID, c.WorkspaceID, c.Status, c.CreatedAt = f.next, f.ws(ctx), domain.StatusActive, time.Now()
	f.items[hash] = &c
	return &c, nil
}
func (f *mhTokens) SetStatus(ctx context.Context, id int64, s string) error {
	for _, t := range f.items {
		if t.ID == id && t.WorkspaceID == f.ws(ctx) {
			t.Status = s
			return nil
		}
	}
	return domain.ErrNotFound
}
func (f *mhTokens) Delete(ctx context.Context, id int64) error {
	for h, t := range f.items {
		if t.ID == id && t.WorkspaceID == f.ws(ctx) {
			delete(f.items, h)
			return nil
		}
	}
	return domain.ErrNotFound
}
func (f *mhTokens) FindByHash(_ context.Context, h string) (*domain.McpToken, error) {
	if t, ok := f.items[h]; ok {
		c := *t
		return &c, nil
	}
	return nil, domain.ErrNotFound
}
func (f *mhTokens) Touch(context.Context, int64, time.Time) error { return nil }

type mcpEnvT struct {
	h       http.Handler
	members *mhMembers
	signer  *session.Signer
}

const (
	mhAdminID  = 1
	mhMemberID = 2
	mhAdmin2ID = 3
	mhSuperID  = 4
)

func newMcpHTTP(t *testing.T) *mcpEnvT {
	t.Helper()
	users := &mhUsers{byID: map[int64]*domain.AdminUser{
		mhAdminID:  {ID: mhAdminID, Username: "boss", Status: domain.StatusActive},
		mhMemberID: {ID: mhMemberID, Username: "mem", Status: domain.StatusActive},
		mhAdmin2ID: {ID: mhAdmin2ID, Username: "boss2", Status: domain.StatusActive},
		mhSuperID:  {ID: mhSuperID, Username: "root", IsSuper: true, Status: domain.StatusActive},
	}}
	mm := &mhMembers{roles: map[int64]string{mhAdminID: domain.RoleAdmin, mhMemberID: domain.RoleMember, mhAdmin2ID: domain.RoleAdmin}}
	ws := mhWs{}
	membership := admin.NewMembershipUsecase(mm, users, ws)
	tokenUC := admin.NewMcpTokenUsecase(&mhTokens{items: map[string]*domain.McpToken{}}, users, ws, membership)
	tokenUC.SetSealKey("test-seal-key")
	probe := mcp.Tool{Name: "whoami", Description: "返回上下文", InputSchema: map[string]any{"type": "object"},
		Handler: func(ctx context.Context, p *admin.McpPrincipal, _ json.RawMessage) (any, error) {
			id, _ := reqctx.WorkspaceID(ctx)
			return map[string]any{"workspaceId": id, "operator": reqctx.Operator(ctx), "userId": p.User.ID,
				"source": reqctx.Source(ctx), "operatorId": reqctx.OperatorID(ctx)}, nil
		}}
	h := NewRouter(Deps{
		Env: "local-dev", Auth: admin.NewAuthUsecase(users), Workspace: admin.NewWorkspaceUsecase(ws),
		Membership: membership, Team: admin.NewTeamUsecase(mm, users, ws, nil), McpToken: tokenUC,
		McpServer: mcp.NewServer([]mcp.Tool{probe}), MaxBodyBytes: func() int64 { return 2048 },
		SessionSecret: "s3cret-s3cret-s3cret-s3cret", SessionTTL: func() time.Duration { return time.Hour },
	})
	return &mcpEnvT{h: h, members: mm, signer: session.NewSigner("s3cret-s3cret-s3cret-s3cret")}
}

func (e *mcpEnvT) do(method, path, body string, hdr map[string]string, user string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	if user != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: e.signer.Issue(user, time.Hour)})
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, req)
	return w
}

func (e *mcpEnvT) createToken(t *testing.T) (id int64, raw string) {
	t.Helper()
	w := e.do("POST", "/api/admin/mcp-tokens", `{"name":"ci"}`, map[string]string{"X-Workspace-Id": "7"}, "boss")
	if w.Code != 201 {
		t.Fatalf("创建: %d %s", w.Code, w.Body)
	}
	var out McpTokenCreatedDTO
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if !strings.HasPrefix(out.Token, domain.McpTokenPrefix) || out.ID == 0 {
		t.Fatalf("响应: %s", w.Body)
	}
	return out.ID, out.Token
}

func (e *mcpEnvT) rpc(raw, body string) *httptest.ResponseRecorder {
	return e.do("POST", "/mcp", body, map[string]string{"Authorization": "Bearer " + raw}, "")
}

const listBody = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

func TestMcpTokenAdminAPI(t *testing.T) {
	e := newMcpHTTP(t)
	id, raw := e.createToken(t)

	w := e.do("GET", "/api/admin/mcp-tokens", "", map[string]string{"X-Workspace-Id": "7"}, "boss")
	if w.Code != 200 || strings.Contains(w.Body.String(), raw) || !strings.Contains(w.Body.String(), `"tokenPrefix"`) {
		t.Fatalf("列表应脱敏: %d %s", w.Code, w.Body)
	}
	// 普通成员不可管理令牌
	hdr := map[string]string{"X-Workspace-Id": "7"}
	if w := e.do("POST", "/api/admin/mcp-tokens", `{"name":"x"}`, hdr, "mem"); w.Code != 403 {
		t.Fatalf("成员创建应 403: %d", w.Code)
	}
	if w := e.do("GET", "/api/admin/mcp-tokens", "", hdr, "mem"); w.Code != 403 {
		t.Fatalf("成员列表应 403: %d", w.Code)
	}
	if w := e.do("POST", "/api/admin/mcp-tokens", `{"name":""}`, hdr, "boss"); w.Code != 400 {
		t.Fatalf("空名称应 400: %d", w.Code)
	}
	// 停用后立即 401，再启用恢复，删除后 401
	if w := e.rpc(raw, listBody); w.Code != 200 {
		t.Fatalf("初始应可用: %d", w.Code)
	}
	path := "/api/admin/mcp-tokens/" + strconv.FormatInt(id, 10)
	if w := e.do("PUT", path+"/status", `{"status":"disabled"}`, hdr, "boss"); w.Code != 204 {
		t.Fatalf("停用: %d", w.Code)
	}
	if w := e.rpc(raw, listBody); w.Code != 401 {
		t.Fatalf("停用后应 401: %d", w.Code)
	}
	if w := e.do("PUT", path+"/status", `{"status":"active"}`, hdr, "boss"); w.Code != 204 {
		t.Fatalf("启用: %d", w.Code)
	}
	if w := e.rpc(raw, listBody); w.Code != 200 {
		t.Fatalf("启用后应恢复: %d", w.Code)
	}
	if w := e.do("DELETE", path, "", hdr, "boss"); w.Code != 204 {
		t.Fatalf("删除: %d", w.Code)
	}
	if w := e.rpc(raw, listBody); w.Code != 401 {
		t.Fatalf("删除后应 401: %d", w.Code)
	}
}

func TestMcpEndpointAuthAndContext(t *testing.T) {
	e := newMcpHTTP(t)
	_, raw := e.createToken(t)

	w := e.rpc(raw, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"whoami"}}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `workspaceId\":7`) || !strings.Contains(w.Body.String(), `operator\":\"boss\"`) {
		t.Fatalf("上下文应取自令牌: %d %s", w.Code, w.Body)
	}
	// 客户端自带 X-Workspace-Id 不得切换空间
	w = e.do("POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"whoami"}}`,
		map[string]string{"Authorization": "Bearer " + raw, "X-Workspace-Id": "8"}, "")
	if !strings.Contains(w.Body.String(), `workspaceId\":7`) {
		t.Fatalf("不得切换空间: %s", w.Body)
	}

	for name, hdr := range map[string]map[string]string{
		"无头":       nil,
		"网关密钥":     {"Authorization": "Bearer gw_abcdef"},
		"未知令牌":     {"Authorization": "Bearer mcp_unknown"},
		"非 Bearer": {"Authorization": "Basic " + raw},
	} {
		if w := e.do("POST", "/mcp", listBody, hdr, ""); w.Code != 401 {
			t.Fatalf("%s 应 401: %d", name, w.Code)
		}
	}
	// 仅会话 Cookie 不被接受
	if w := e.do("POST", "/mcp", listBody, nil, "boss"); w.Code != 401 {
		t.Fatalf("Cookie 应 401: %d", w.Code)
	}
	if w := e.do("GET", "/mcp", "", map[string]string{"Authorization": "Bearer " + raw}, ""); w.Code != 405 {
		t.Fatalf("GET 应 405: %d", w.Code)
	}
	if w := e.rpc(raw, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); w.Code != 202 || w.Body.Len() != 0 {
		t.Fatalf("通知应 202 空体: %d %q", w.Code, w.Body)
	}
	if w := e.rpc(raw, strings.Repeat("x", 4096)); w.Code != 413 {
		t.Fatalf("超限应 413: %d", w.Code)
	}
}

func TestMcpRealtimePermissionCheck(t *testing.T) {
	e := newMcpHTTP(t)
	_, raw := e.createToken(t)
	delete(e.members.roles, mhAdminID) // 令牌所属用户被移出空间
	if w := e.rpc(raw, listBody); w.Code != 401 {
		t.Fatalf("被移出空间后应拒绝: %d", w.Code)
	}
}

func TestMcpTokenReveal(t *testing.T) {
	e := newMcpHTTP(t)
	id, raw := e.createToken(t) // boss 创建
	hdr := map[string]string{"X-Workspace-Id": "7"}
	path := "/api/admin/mcp-tokens/" + strconv.FormatInt(id, 10) + "/token"

	reveal := func(user string) *httptest.ResponseRecorder { return e.do("GET", path, "", hdr, user) }
	w := reveal("boss") // 所属用户
	var got McpTokenValueDTO
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if w.Code != 200 || got.Token != raw || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("本人查看: %d %s", w.Code, w.Body)
	}
	if w := e.rpc(got.Token, listBody); w.Code != 200 { // 取回的值可用
		t.Fatalf("取回的令牌应可用: %d", w.Code)
	}
	if w := reveal("boss2"); w.Code != 403 || strings.Contains(w.Body.String(), raw) { // 其他管理员不能借此提权
		t.Fatalf("他人管理员应 403: %d %s", w.Code, w.Body)
	}
	if w := reveal("mem"); w.Code != 403 { // 普通成员连管理权限都没有
		t.Fatalf("普通成员应 403: %d", w.Code)
	}
	if w := reveal("root"); w.Code != 200 || !strings.Contains(w.Body.String(), raw) { // 超级管理员
		t.Fatalf("超管应可看: %d %s", w.Code, w.Body)
	}
	if w := e.do("GET", "/api/admin/mcp-tokens/999/token", "", hdr, "boss"); w.Code != 404 {
		t.Fatalf("不存在应 404: %d", w.Code)
	}
	if l := e.do("GET", "/api/admin/mcp-tokens", "", hdr, "boss"); !strings.Contains(l.Body.String(), `"viewable":true`) || strings.Contains(l.Body.String(), raw) {
		t.Fatalf("列表应标记 viewable 且不含令牌: %s", l.Body)
	}
}
