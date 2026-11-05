package admin

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/port"
)

type fakeInviteRepo struct {
	port.InvitationRepository
	byID    map[int64]*domain.Invitation
	hashes  map[int64]string
	members map[[2]int64]string
	bound   map[int64]string
	nextID  int64
	sendErr string
}

func newFakeInviteRepo() *fakeInviteRepo {
	return &fakeInviteRepo{byID: map[int64]*domain.Invitation{}, hashes: map[int64]string{}, members: map[[2]int64]string{}, bound: map[int64]string{}}
}

func (f *fakeInviteRepo) Create(_ context.Context, ws int64, email, role, hash, by string, exp time.Time) (*domain.Invitation, error) {
	f.nextID++
	inv := &domain.Invitation{ID: f.nextID, WorkspaceID: ws, WorkspaceName: "W", Email: email, Role: role, Status: domain.InvitePending, InvitedBy: by, ExpiresAt: exp}
	f.byID[inv.ID], f.hashes[inv.ID] = inv, hash
	return inv, nil
}
func (f *fakeInviteRepo) Get(_ context.Context, id, ws int64) (*domain.Invitation, error) {
	if i, ok := f.byID[id]; ok && i.WorkspaceID == ws {
		return i, nil
	}
	return nil, domain.ErrNotFound
}
func (f *fakeInviteRepo) GetPendingByEmail(_ context.Context, ws int64, email string) (*domain.Invitation, error) {
	for _, i := range f.byID {
		if i.WorkspaceID == ws && i.Email == email && i.Status == domain.InvitePending {
			return i, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (f *fakeInviteRepo) GetByTokenHash(_ context.Context, h string) (*domain.Invitation, error) {
	for id, hh := range f.hashes {
		if hh == h {
			return f.byID[id], nil
		}
	}
	return nil, domain.ErrNotFound
}
func (f *fakeInviteRepo) ListPending(_ context.Context, ws int64) ([]domain.Invitation, error) {
	var out []domain.Invitation
	for _, i := range f.byID {
		if i.WorkspaceID == ws && i.Status == domain.InvitePending {
			out = append(out, *i)
		}
	}
	return out, nil
}
func (f *fakeInviteRepo) Refresh(_ context.Context, id int64, hash, role, by string, exp time.Time) (*domain.Invitation, error) {
	i := f.byID[id]
	f.hashes[id], i.Role, i.InvitedBy, i.ExpiresAt = hash, role, by, exp
	return i, nil
}
func (f *fakeInviteRepo) MarkSent(_ context.Context, _ int64, e string) error {
	f.sendErr = e
	return nil
}
func (f *fakeInviteRepo) MemberRole(_ context.Context, ws, uid int64) (string, error) {
	if r, ok := f.members[[2]int64{ws, uid}]; ok {
		return r, nil
	}
	return "", domain.ErrNotFound
}
func (f *fakeInviteRepo) accept(inv *domain.Invitation, uid int64) error {
	if inv.Status != domain.InvitePending {
		return domain.ErrNotFound
	}
	inv.Status = domain.InviteAccepted
	f.members[[2]int64{inv.WorkspaceID, uid}] = inv.Role
	return nil
}
func (f *fakeInviteRepo) AcceptExisting(_ context.Context, inv *domain.Invitation, uid int64, bind string) error {
	if bind != "" {
		f.bound[uid] = bind
	}
	return f.accept(inv, uid)
}
func (f *fakeInviteRepo) AcceptWithNewUser(_ context.Context, inv *domain.Invitation, username, name, hash string) (*domain.AdminUser, error) {
	u := &domain.AdminUser{ID: 100, Username: username, DisplayName: name, Email: inv.Email}
	return u, f.accept(inv, u.ID)
}

type teamFakeUsers struct {
	port.AdminUserRepository
	byEmail map[string]*domain.AdminUser
	byID    map[int64]*domain.AdminUser
}

func (f *teamFakeUsers) GetByEmail(_ context.Context, e string) (*domain.AdminUser, error) {
	if u, ok := f.byEmail[e]; ok {
		return u, nil
	}
	return nil, domain.ErrNotFound
}
func (f *teamFakeUsers) Get(_ context.Context, id int64) (*domain.AdminUser, error) {
	if u, ok := f.byID[id]; ok {
		return u, nil
	}
	return nil, domain.ErrNotFound
}

type teamFakeWorkspaces struct{ port.WorkspaceRepository }

func (teamFakeWorkspaces) Get(_ context.Context, id int64) (*domain.Workspace, error) {
	return &domain.Workspace{ID: id, Name: "研发组"}, nil
}

type teamFakeMailer struct {
	sent []string
	err  error
}

func (m *teamFakeMailer) Send(_ context.Context, to, _, _, text string) error {
	if m.err == nil {
		m.sent = append(m.sent, to+"|"+text)
	}
	return m.err
}

type teamEnv struct {
	uc    *TeamUsecase
	repo  *fakeInviteRepo
	users *teamFakeUsers
	mail  *teamFakeMailer
}

func newTeamEnv() *teamEnv {
	repo, users, mail := newFakeInviteRepo(), &teamFakeUsers{byEmail: map[string]*domain.AdminUser{}, byID: map[int64]*domain.AdminUser{}}, &teamFakeMailer{}
	return &teamEnv{uc: NewTeamUsecase(repo, users, teamFakeWorkspaces{}, mail), repo: repo, users: users, mail: mail}
}

func tokenFromURL(u string) string { return u[strings.LastIndex(u, "/")+1:] }

func httpStatus(err error) int {
	if err == nil {
		return 0
	}
	return apperr.As(err).Status
}

func TestInviteSendsLinkAndResendInvalidatesOldToken(t *testing.T) {
	e := newTeamEnv()
	ctx := context.Background()
	res, err := e.uc.Invite(ctx, 1, " Bob@Example.com ", domain.RoleMember, "https://hub.example.com/")
	if err != nil || !res.EmailSent {
		t.Fatalf("邀请失败: %v %+v", err, res)
	}
	if res.Invitation.Email != "bob@example.com" || !strings.HasPrefix(res.InviteURL, "https://hub.example.com/invitations/") {
		t.Fatalf("邮箱未规整或链接不对: %+v", res)
	}
	if len(e.mail.sent) != 1 || !strings.Contains(e.mail.sent[0], res.InviteURL) {
		t.Fatalf("邮件应包含邀请链接: %v", e.mail.sent)
	}
	old := tokenFromURL(res.InviteURL)

	// 重复邀请同一邮箱 = 重发：沿用同一条记录，旧 token 失效
	res2, err := e.uc.Invite(ctx, 1, "bob@example.com", domain.RoleAdmin, "https://hub.example.com")
	if err != nil || res2.Invitation.ID != res.Invitation.ID || res2.Invitation.Role != domain.RoleAdmin {
		t.Fatalf("重复邀请应覆盖原记录: %v %+v", err, res2)
	}
	if _, err := e.uc.Preview(ctx, old); httpStatus(err) != 404 {
		t.Fatalf("旧 token 应失效, got %v", err)
	}
	if p, err := e.uc.Preview(ctx, tokenFromURL(res2.InviteURL)); err != nil || p.WorkspaceName != "W" || p.UserExists {
		t.Fatalf("预览异常: %v %+v", err, p)
	}
}

func TestInviteValidationAndConflicts(t *testing.T) {
	e := newTeamEnv()
	ctx := context.Background()
	if _, err := e.uc.Invite(ctx, 1, "not-an-email", domain.RoleMember, "https://h"); httpStatus(err) != 400 {
		t.Fatalf("非法邮箱应 400: %v", err)
	}
	if _, err := e.uc.Invite(ctx, 1, "a@b.com", "owner", "https://h"); httpStatus(err) != 400 {
		t.Fatalf("非法角色应 400: %v", err)
	}
	if _, err := e.uc.Invite(ctx, 1, "a@b.com", domain.RoleMember, ""); httpStatus(err) != 400 {
		t.Fatalf("缺站点地址应 400: %v", err)
	}
	e.users.byEmail["m@b.com"] = &domain.AdminUser{ID: 7}
	e.repo.members[[2]int64{1, 7}] = domain.RoleMember
	if _, err := e.uc.Invite(ctx, 1, "m@b.com", domain.RoleMember, "https://h"); httpStatus(err) != 409 {
		t.Fatalf("已是成员应 409: %v", err)
	}
	e.users.byEmail["s@b.com"] = &domain.AdminUser{ID: 8, IsSuper: true}
	if _, err := e.uc.Invite(ctx, 1, "s@b.com", domain.RoleMember, "https://h"); httpStatus(err) != 400 {
		t.Fatalf("超级管理员应 400: %v", err)
	}
}

func TestInviteMailFailureKeepsLink(t *testing.T) {
	e := newTeamEnv()
	e.mail.err = errors.New("smtp down")
	res, err := e.uc.Invite(context.Background(), 1, "a@b.com", domain.RoleMember, "https://h")
	if err != nil || res.EmailSent || res.SendError == "" || res.InviteURL == "" {
		t.Fatalf("发信失败应保留链接并返回原因: %v %+v", err, res)
	}
	if e.repo.sendErr == "" {
		t.Fatal("失败原因应落库")
	}
}

func TestAcceptRules(t *testing.T) {
	e := newTeamEnv()
	ctx := context.Background()
	res, _ := e.uc.Invite(ctx, 1, "a@b.com", domain.RoleAdmin, "https://h")
	token := tokenFromURL(res.InviteURL)

	e.users.byID[1] = &domain.AdminUser{ID: 1, Email: "other@b.com"}
	if _, err := e.uc.Accept(ctx, token, 1); httpStatus(err) != 403 {
		t.Fatalf("邮箱不一致应 403: %v", err)
	}
	e.users.byID[2] = &domain.AdminUser{ID: 2, IsSuper: true}
	if _, err := e.uc.Accept(ctx, token, 2); httpStatus(err) != 400 {
		t.Fatalf("超级管理员应 400: %v", err)
	}
	e.users.byID[3] = &domain.AdminUser{ID: 3} // 存量账号无邮箱：绑定
	ws, err := e.uc.Accept(ctx, token, 3)
	if err != nil || ws != 1 || e.repo.bound[3] != "a@b.com" || e.repo.members[[2]int64{1, 3}] != domain.RoleAdmin {
		t.Fatalf("接受失败: %v ws=%d bound=%v members=%v", err, ws, e.repo.bound, e.repo.members)
	}
	if _, err := e.uc.Accept(ctx, token, 3); httpStatus(err) != 410 {
		t.Fatalf("重复使用应 410: %v", err)
	}
}

func TestExpiredInvitation(t *testing.T) {
	e := newTeamEnv()
	ctx := context.Background()
	res, _ := e.uc.Invite(ctx, 1, "a@b.com", domain.RoleMember, "https://h")
	e.uc.now = func() time.Time { return time.Now().Add(InviteTTL + time.Hour) }
	if _, err := e.uc.Preview(ctx, tokenFromURL(res.InviteURL)); httpStatus(err) != 410 {
		t.Fatalf("过期应 410: %v", err)
	}
	list, _ := e.uc.Invitations(ctx, 1)
	if len(list) != 1 || list[0].Status != domain.InviteExpired {
		t.Fatalf("列表应标记过期: %+v", list)
	}
}

func TestRegisterByInvitation(t *testing.T) {
	e := newTeamEnv()
	ctx := context.Background()
	res, _ := e.uc.Invite(ctx, 1, "new@b.com", domain.RoleMember, "https://h")
	token := tokenFromURL(res.InviteURL)

	if _, err := e.uc.Register(ctx, token, "x", "新人", "password123"); httpStatus(err) != 400 {
		t.Fatalf("用户名过短应 400: %v", err)
	}
	if _, err := e.uc.Register(ctx, token, "newbie", "新人", "short"); httpStatus(err) != 400 {
		t.Fatalf("密码过短应 400: %v", err)
	}
	u, err := e.uc.Register(ctx, token, "newbie", "新人", "password123")
	if err != nil || u.Email != "new@b.com" || e.repo.members[[2]int64{1, u.ID}] != domain.RoleMember {
		t.Fatalf("注册失败: %v %+v", err, u)
	}
	if _, err := e.uc.Register(ctx, token, "newbie2", "新人", "password123"); httpStatus(err) != 410 {
		t.Fatalf("邀请已使用应 410: %v", err)
	}

	res2, _ := e.uc.Invite(ctx, 1, "dup@b.com", domain.RoleMember, "https://h")
	e.users.byEmail["dup@b.com"] = &domain.AdminUser{ID: 9}
	if _, err := e.uc.Register(ctx, tokenFromURL(res2.InviteURL), "dupper", "D", "password123"); httpStatus(err) != 409 {
		t.Fatalf("邮箱已注册应 409: %v", err)
	}
}

func TestSetRoleAndRemoveGuardSelf(t *testing.T) {
	e := newTeamEnv()
	if err := e.uc.SetMemberRole(context.Background(), 1, 5, 5, domain.RoleMember); httpStatus(err) != 409 {
		t.Fatalf("不能改自己角色: %v", err)
	}
	if err := e.uc.RemoveMember(context.Background(), 1, 5, 5); httpStatus(err) != 409 {
		t.Fatalf("不能移除自己: %v", err)
	}
	if err := e.uc.SetMemberRole(context.Background(), 1, 5, 6, "root"); httpStatus(err) != 400 {
		t.Fatalf("非法角色: %v", err)
	}
}
