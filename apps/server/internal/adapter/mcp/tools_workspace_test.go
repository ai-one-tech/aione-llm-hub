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

// ---- 内存 fake ----

type wsStore struct {
	spaces  map[int64]*domain.Workspace
	roles   map[int64]map[int64]string // workspaceID -> userID -> role
	invs    map[int64]*domain.Invitation
	nextInv int64
}

type wsWorkspaceRepo struct{ s *wsStore }

func (r wsWorkspaceRepo) List(context.Context) ([]domain.Workspace, error) {
	var out []domain.Workspace
	for id := int64(1); id <= 10; id++ {
		if w, ok := r.s.spaces[id]; ok {
			out = append(out, *w)
		}
	}
	return out, nil
}
func (r wsWorkspaceRepo) Get(_ context.Context, id int64) (*domain.Workspace, error) {
	if w, ok := r.s.spaces[id]; ok {
		c := *w
		return &c, nil
	}
	return nil, domain.ErrNotFound
}
func (r wsWorkspaceRepo) Create(_ context.Context, code, name, by string) (*domain.Workspace, error) {
	for _, w := range r.s.spaces {
		if w.Code == code {
			return nil, domain.ErrConflict
		}
	}
	id := int64(len(r.s.spaces) + 1)
	w := &domain.Workspace{ID: id, Code: code, Name: name, CreatedBy: by}
	r.s.spaces[id] = w
	return w, nil
}
func (r wsWorkspaceRepo) Update(_ context.Context, id int64, name string) (*domain.Workspace, error) {
	w, ok := r.s.spaces[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	w.Name = name
	c := *w
	return &c, nil
}
func (r wsWorkspaceRepo) Delete(_ context.Context, id int64) error {
	if _, ok := r.s.spaces[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.s.spaces, id)
	return nil
}

type wsInvRepo struct {
	port.InvitationRepository
	s *wsStore
}

func (r wsInvRepo) MemberRole(_ context.Context, ws, uid int64) (string, error) {
	if role, ok := r.s.roles[ws][uid]; ok {
		return role, nil
	}
	return "", domain.ErrNotFound
}
func (r wsInvRepo) RolesByUser(_ context.Context, uid int64) (map[int64]string, error) {
	out := map[int64]string{}
	for ws, m := range r.s.roles {
		if role, ok := m[uid]; ok {
			out[ws] = role
		}
	}
	return out, nil
}
func (r wsInvRepo) ListMembers(_ context.Context, ws int64) ([]domain.WorkspaceMember, error) {
	var out []domain.WorkspaceMember
	for uid, role := range r.s.roles[ws] {
		out = append(out, domain.WorkspaceMember{UserID: uid, Username: "u", Role: role, Status: "active"})
	}
	return out, nil
}
func (r wsInvRepo) SetMemberRole(_ context.Context, ws, uid int64, role string) error {
	if _, ok := r.s.roles[ws][uid]; !ok {
		return domain.ErrNotFound
	}
	r.s.roles[ws][uid] = role
	return nil
}
func (r wsInvRepo) RemoveMember(_ context.Context, ws, uid int64) error {
	if _, ok := r.s.roles[ws][uid]; !ok {
		return domain.ErrNotFound
	}
	delete(r.s.roles[ws], uid)
	return nil
}
func (r wsInvRepo) ListPending(_ context.Context, ws int64) ([]domain.Invitation, error) {
	var out []domain.Invitation
	for _, i := range r.s.invs {
		if i.WorkspaceID == ws && i.Status == domain.InvitePending {
			out = append(out, *i)
		}
	}
	return out, nil
}
func (r wsInvRepo) GetPendingByEmail(context.Context, int64, string) (*domain.Invitation, error) {
	return nil, domain.ErrNotFound
}
func (r wsInvRepo) Create(_ context.Context, ws int64, email, role, _, by string, exp time.Time) (*domain.Invitation, error) {
	r.s.nextInv++
	i := &domain.Invitation{ID: r.s.nextInv, WorkspaceID: ws, Email: email, Role: role, Status: domain.InvitePending, InvitedBy: by, ExpiresAt: exp}
	r.s.invs[i.ID] = i
	return i, nil
}
func (r wsInvRepo) MarkSent(context.Context, int64, string) error { return nil }

type wsUserRepo struct{ port.AdminUserRepository }

func (wsUserRepo) GetByEmail(context.Context, string) (*domain.AdminUser, error) {
	return nil, domain.ErrNotFound
}

type wsMemberRepo struct {
	port.MembershipRepository
	s *wsStore
}

func (r wsMemberRepo) ListWorkspacesByUser(_ context.Context, uid int64) ([]domain.Workspace, error) {
	var out []domain.Workspace
	for id := int64(1); id <= 10; id++ {
		if _, ok := r.s.roles[id][uid]; ok {
			if w, ok := r.s.spaces[id]; ok {
				out = append(out, *w)
			}
		}
	}
	return out, nil
}

// 空间 1(alpha): 用户 10 admin, 11 member；空间 2(beta): 用户 12 admin。
func wsFixture() (*wsStore, Deps, map[string]Tool) {
	s := &wsStore{
		spaces: map[int64]*domain.Workspace{
			1: {ID: 1, Code: "alpha", Name: "Alpha"},
			2: {ID: 2, Code: "beta", Name: "Beta"},
		},
		roles: map[int64]map[int64]string{
			1: {10: domain.RoleAdmin, 11: domain.RoleMember},
			2: {12: domain.RoleAdmin},
		},
		invs: map[int64]*domain.Invitation{},
	}
	wsRepo := wsWorkspaceRepo{s}
	users := wsUserRepo{}
	team := admin.NewTeamUsecase(wsInvRepo{s: s}, users, wsRepo, nil)
	team.SetBaseURL(func() string { return "https://hub.example.com" })
	d := Deps{
		Workspace:  admin.NewWorkspaceUsecase(wsRepo),
		Membership: admin.NewMembershipUsecase(wsMemberRepo{s: s}, users, wsRepo),
		Team:       team,
	}
	tools := map[string]Tool{}
	for _, t := range workspaceTools(d) {
		tools[t.Name] = t
	}
	return s, d, tools
}

func wsPrincipal(id int64, super bool) *admin.McpPrincipal {
	return &admin.McpPrincipal{Token: domain.McpToken{ID: 99, WorkspaceID: 1}, User: domain.AdminUser{ID: id, IsSuper: super}}
}

func wsCall(t *testing.T, tools map[string]Tool, name string, p *admin.McpPrincipal, a string) (string, error) {
	t.Helper()
	tool, ok := tools[name]
	if !ok {
		t.Fatalf("工具不存在: %s", name)
	}
	res, err := tool.Handler(context.Background(), p, json.RawMessage(a))
	if err != nil {
		return "", err
	}
	b, _ := json.Marshal(res)
	return string(b), nil
}

func wsStatus(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		t.Fatal("期望错误，实际成功")
	}
	return apperr.As(err).Status
}

func TestWorkspaceToolsRegistered(t *testing.T) {
	_, _, tools := wsFixture()
	for _, n := range []string{"workspace_list", "workspace_get", "workspace_create", "workspace_update", "workspace_delete",
		"workspace_member_list", "workspace_member_set_role", "workspace_member_remove",
		"workspace_invitation_list", "workspace_invitation_create", "workspace_invitation_resend", "workspace_invitation_revoke"} {
		if _, ok := tools[n]; !ok {
			t.Errorf("缺少工具 %s", n)
		}
	}
}

func TestWorkspaceCreateSuperOnly(t *testing.T) {
	s, _, tools := wsFixture()
	_, err := wsCall(t, tools, "workspace_create", wsPrincipal(10, false), `{"code":"gamma","name":"G"}`)
	if st := wsStatus(t, err); st != 403 {
		t.Fatalf("status=%d", st)
	}
	if len(s.spaces) != 2 {
		t.Fatal("不应创建")
	}
	if _, err := wsCall(t, tools, "workspace_create", wsPrincipal(1, true), `{"code":"gamma","name":"G"}`); err != nil {
		t.Fatal(err)
	}
	_, err = wsCall(t, tools, "workspace_create", wsPrincipal(1, true), `{"code":"gamma","name":"G"}`)
	if st := wsStatus(t, err); st != 409 {
		t.Fatalf("重复 code status=%d", st)
	}
}

func TestWorkspaceMemberForbidden(t *testing.T) {
	s, _, tools := wsFixture()
	member := wsPrincipal(11, false)
	for name, a := range map[string]string{
		"workspace_member_remove":     `{"workspaceId":1,"userId":10}`,
		"workspace_invitation_create": `{"workspaceId":1,"email":"a@b.com","role":"member"}`,
		"workspace_update":            `{"workspaceId":1,"name":"X"}`,
		"workspace_invitation_list":   `{"workspaceId":1}`,
	} {
		_, err := wsCall(t, tools, name, member, a)
		if st := wsStatus(t, err); st != 403 {
			t.Errorf("%s status=%d", name, st)
		}
	}
	if s.spaces[1].Name != "Alpha" || s.roles[1][10] != domain.RoleAdmin || len(s.invs) != 0 {
		t.Fatal("数据不应被修改")
	}
}

func TestWorkspaceGetNoAccessNotFound(t *testing.T) {
	_, _, tools := wsFixture()
	// 用户 10 对空间 2 无权访问；令牌绑定空间 1 不影响判定
	_, err := wsCall(t, tools, "workspace_get", wsPrincipal(10, false), `{"workspaceId":2}`)
	if st := wsStatus(t, err); st != 404 || apperr.As(err).Message != "工作空间不存在" {
		t.Fatalf("err=%v", err)
	}
	// 不存在的空间表现一致
	_, err = wsCall(t, tools, "workspace_get", wsPrincipal(10, false), `{"workspaceId":77}`)
	if st := wsStatus(t, err); st != 404 {
		t.Fatalf("status=%d", st)
	}
	if out, err := wsCall(t, tools, "workspace_get", wsPrincipal(11, false), `{"workspaceId":1}`); err != nil || !strings.Contains(out, `"role":"member"`) {
		t.Fatalf("out=%s err=%v", out, err)
	}
}

func TestWorkspaceNoSelfChange(t *testing.T) {
	s, _, tools := wsFixture()
	admin10 := wsPrincipal(10, false)
	_, err := wsCall(t, tools, "workspace_member_remove", admin10, `{"workspaceId":1,"userId":10}`)
	if st := wsStatus(t, err); st != 409 {
		t.Fatalf("status=%d", st)
	}
	_, err = wsCall(t, tools, "workspace_member_set_role", admin10, `{"workspaceId":1,"userId":10,"role":"member"}`)
	if st := wsStatus(t, err); st != 409 {
		t.Fatalf("status=%d", st)
	}
	if s.roles[1][10] != domain.RoleAdmin {
		t.Fatal("角色不应变化")
	}
	// 管理员调整他人成功
	if _, err := wsCall(t, tools, "workspace_member_set_role", admin10, `{"workspaceId":1,"userId":11,"role":"admin"}`); err != nil || s.roles[1][11] != domain.RoleAdmin {
		t.Fatalf("err=%v", err)
	}
}

func TestWorkspaceDeleteConfirmCode(t *testing.T) {
	s, _, tools := wsFixture()
	admin10 := wsPrincipal(10, false)
	for _, a := range []string{`{"workspaceId":1,"confirmCode":"wrong"}`, `{"workspaceId":1}`} {
		_, err := wsCall(t, tools, "workspace_delete", admin10, a)
		if st := wsStatus(t, err); st != 400 {
			t.Fatalf("status=%d", st)
		}
	}
	if _, ok := s.spaces[1]; !ok {
		t.Fatal("空间不应被删除")
	}
	if _, err := wsCall(t, tools, "workspace_delete", admin10, `{"workspaceId":1,"confirmCode":"alpha"}`); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.spaces[1]; ok {
		t.Fatal("空间应被删除")
	}
}

func TestWorkspaceInvitationOutputNoLink(t *testing.T) {
	_, _, tools := wsFixture()
	admin10 := wsPrincipal(10, false)
	out, err := wsCall(t, tools, "workspace_invitation_create", admin10, `{"workspaceId":1,"email":"new@x.com","role":"member"}`)
	if err != nil {
		t.Fatal(err)
	}
	list, err := wsCall(t, tools, "workspace_invitation_list", admin10, `{"workspaceId":1}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{out, list} {
		low := strings.ToLower(s)
		if strings.Contains(low, "http") || strings.Contains(low, "token") || strings.Contains(low, "url") || strings.Contains(low, "invitations/") {
			t.Fatalf("输出含链接/令牌: %s", s)
		}
	}
	if !strings.Contains(out, `"emailSent":false`) || !strings.Contains(out, "new@x.com") {
		t.Fatalf("out=%s", out)
	}
}

func TestWorkspaceListOnlyJoined(t *testing.T) {
	_, _, tools := wsFixture()
	out, err := wsCall(t, tools, "workspace_list", wsPrincipal(11, false), `{}`)
	if err != nil {
		t.Fatal(err)
	}
	var items []wsOut
	if err := json.Unmarshal([]byte(out), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != 1 || items[0].Role != domain.RoleMember {
		t.Fatalf("items=%+v", items)
	}
	out, _ = wsCall(t, tools, "workspace_list", wsPrincipal(1, true), `{}`)
	_ = json.Unmarshal([]byte(out), &items)
	if len(items) != 2 || items[0].Role != domain.RoleSuper {
		t.Fatalf("super items=%+v", items)
	}
}

func TestWorkspaceListFilters(t *testing.T) {
	_, _, tools := wsFixture()
	out, err := wsCall(t, tools, "workspace_list", wsPrincipal(1, true), `{"keyword":"BETA"}`)
	if err != nil {
		t.Fatal(err)
	}
	var items []wsOut
	_ = json.Unmarshal([]byte(out), &items)
	if len(items) != 1 || items[0].Code != "beta" {
		t.Fatalf("keyword 过滤异常: %s", out)
	}
	out, _ = wsCall(t, tools, "workspace_list", wsPrincipal(1, true), `{"role":"super"}`)
	_ = json.Unmarshal([]byte(out), &items)
	if len(items) != 2 {
		t.Fatalf("super 应在全部空间角色为 super: %s", out)
	}
}

func TestWorkspaceMemberListFilters(t *testing.T) {
	_, _, tools := wsFixture()
	out, err := wsCall(t, tools, "workspace_member_list", wsPrincipal(10, false), `{"workspaceId":1,"role":"member"}`)
	if err != nil {
		t.Fatal(err)
	}
	var res struct {
		Members []wsMemberOut `json:"members"`
	}
	_ = json.Unmarshal([]byte(out), &res)
	if len(res.Members) != 1 || res.Members[0].UserID != 11 {
		t.Fatalf("role 过滤异常: %s", out)
	}
	out, _ = wsCall(t, tools, "workspace_member_list", wsPrincipal(10, false), `{"workspaceId":1,"keyword":"nope-no-match"}`)
	_ = json.Unmarshal([]byte(out), &res)
	if len(res.Members) != 0 {
		t.Fatalf("keyword 不匹配应为空: %s", out)
	}
}

func TestWorkspaceInvitationListFilters(t *testing.T) {
	_, _, tools := wsFixture()
	if _, err := wsCall(t, tools, "workspace_invitation_create", wsPrincipal(10, false), `{"workspaceId":1,"email":"a@example.com","role":"member"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := wsCall(t, tools, "workspace_invitation_create", wsPrincipal(10, false), `{"workspaceId":1,"email":"b@example.com","role":"admin"}`); err != nil {
		t.Fatal(err)
	}
	out, err := wsCall(t, tools, "workspace_invitation_list", wsPrincipal(10, false), `{"workspaceId":1,"keyword":"a@"}`)
	if err != nil {
		t.Fatal(err)
	}
	var items []wsInvitationOut
	_ = json.Unmarshal([]byte(out), &items)
	if len(items) != 1 || items[0].Email != "a@example.com" {
		t.Fatalf("keyword 过滤异常: %s", out)
	}
	out, _ = wsCall(t, tools, "workspace_invitation_list", wsPrincipal(10, false), `{"workspaceId":1,"role":"admin"}`)
	_ = json.Unmarshal([]byte(out), &items)
	if len(items) != 1 || items[0].Email != "b@example.com" {
		t.Fatalf("role 过滤异常: %s", out)
	}
}

func TestWorkspaceCurrent(t *testing.T) {
	_, _, tools := wsFixture()
	// 用户 10 是空间 1(alpha) 的管理员，令牌绑定空间 1
	out, err := wsCall(t, tools, "workspace_current", wsPrincipal(10, false), `{}`)
	if err != nil {
		t.Fatal(err)
	}
	var cur wsCurrentOut
	if err := json.Unmarshal([]byte(out), &cur); err != nil {
		t.Fatal(err)
	}
	if cur.Workspace.ID != 1 || cur.Workspace.Code != "alpha" || cur.Workspace.Current == nil || !*cur.Workspace.Current {
		t.Fatalf("当前空间异常: %+v", cur.Workspace)
	}
	if !cur.CanManage || cur.User.ID != 10 {
		t.Fatalf("身份/权限异常: %+v %+v", cur.User, cur.CanManage)
	}
	if cur.Token.ID != 99 {
		t.Fatalf("令牌信息异常: %+v", cur.Token)
	}

	// 用户 11 是空间 1 的普通成员，无管理权
	out, _ = wsCall(t, tools, "workspace_current", wsPrincipal(11, false), `{}`)
	_ = json.Unmarshal([]byte(out), &cur)
	if cur.CanManage {
		t.Fatal("member 不应具备管理权")
	}

	// 用户不在令牌绑定空间时，应表现为「不存在」
	_, err = wsCall(t, tools, "workspace_current", wsPrincipal(12, false), `{}`)
	if wsStatus(t, err) != 404 {
		t.Fatalf("期望 404，得到 %v", err)
	}
}
