package admin

import (
	"context"
	"regexp"
	"testing"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/session"
	"aione-llm-hub/server/internal/usecase/port"
)

type fakeCodes struct {
	items  []*port.EmailCode
	nextID int64
}

func (f *fakeCodes) Create(_ context.Context, email, hash string, exp time.Time) error {
	f.nextID++
	f.items = append(f.items, &port.EmailCode{ID: f.nextID, Email: email, CodeHash: hash, ExpiresAt: exp, CreatedAt: time.Now()})
	return nil
}
func (f *fakeCodes) Latest(_ context.Context, email string) (*port.EmailCode, error) {
	for i := len(f.items) - 1; i >= 0; i-- {
		if f.items[i].Email == email {
			c := *f.items[i]
			return &c, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (f *fakeCodes) AddAttempt(_ context.Context, id int64) error {
	f.items[id-1].Attempts++
	return nil
}
func (f *fakeCodes) Consume(_ context.Context, id int64) error {
	if f.items[id-1].ConsumedAt != nil {
		return domain.ErrNotFound
	}
	now := time.Now()
	f.items[id-1].ConsumedAt = &now
	return nil
}
func (f *fakeCodes) DeleteStale(context.Context) error { return nil }

type fakeMailer struct{ lastText string }

func (m *fakeMailer) Send(_ context.Context, _, _, _, text string) error {
	m.lastText = text
	return nil
}

type fakeWorkspaces struct{ items map[string]int64 }

func (f *fakeWorkspaces) List(context.Context) ([]domain.Workspace, error) { return nil, nil }
func (f *fakeWorkspaces) Get(context.Context, int64) (*domain.Workspace, error) {
	return nil, domain.ErrNotFound
}
func (f *fakeWorkspaces) Create(_ context.Context, code, name, by string) (*domain.Workspace, error) {
	if _, ok := f.items[code]; ok {
		return nil, domain.ErrConflict
	}
	id := int64(len(f.items) + 1)
	f.items[code] = id
	return &domain.Workspace{ID: id, Code: code, Name: name, CreatedBy: by}, nil
}
func (f *fakeWorkspaces) Update(context.Context, int64, string) (*domain.Workspace, error) {
	return nil, domain.ErrNotFound
}
func (f *fakeWorkspaces) Delete(context.Context, int64) error { return nil }

type fakeMembers struct {
	byUser map[int64][]int64
	roles  map[int64]string
}

func (f *fakeMembers) SetMemberRole(_ context.Context, _, uid int64, role string) error {
	f.roles[uid] = role
	return nil
}

func (f *fakeMembers) List(context.Context) ([]domain.Membership, error) { return nil, nil }
func (f *fakeMembers) ListWorkspacesByUser(context.Context, int64) ([]domain.Workspace, error) {
	return nil, nil
}
func (f *fakeMembers) IsMember(context.Context, int64, int64) (bool, error)      { return false, nil }
func (f *fakeMembers) SetWorkspaceMembers(context.Context, int64, []int64) error { return nil }
func (f *fakeMembers) SetUserWorkspaces(_ context.Context, uid int64, ids []int64) error {
	f.byUser[uid] = ids
	return nil
}

func newRegisterFixture() (*RegisterUsecase, *fakeUsers, *fakeCodes, *fakeMailer, *fakeWorkspaces, *fakeMembers) {
	users, codes, ml := newFakeUsers(), &fakeCodes{}, &fakeMailer{}
	ws, mem := &fakeWorkspaces{items: map[string]int64{}}, &fakeMembers{byUser: map[int64][]int64{}, roles: map[int64]string{}}
	return NewRegisterUsecase(users, codes, ml, ws, mem, mem, session.NewSigner("test-secret-test-secret-test-secret")), users, codes, ml, ws, mem
}

var sixDigits = regexp.MustCompile(`\d{6}`)

func TestRegisterNewUserFlow(t *testing.T) {
	ctx := context.Background()
	uc, users, _, ml, ws, mem := newRegisterFixture()

	if err := uc.SendCode(ctx, " Bob@Example.com "); err != nil {
		t.Fatal(err)
	}
	code := sixDigits.FindString(ml.lastText)
	res, err := uc.VerifyCode(ctx, "bob@example.com", code)
	if err != nil || !res.IsNewUser || res.RegisterToken == "" {
		t.Fatalf("应进入完善信息步骤: %+v %v", res, err)
	}
	// 验证码一次性
	if _, err := uc.VerifyCode(ctx, "bob@example.com", code); statusOf(err) != 400 {
		t.Fatalf("验证码不应可重复使用: %v", err)
	}
	user, err := uc.Complete(ctx, res.RegisterToken, "bob", "password123")
	if err != nil || user.Email != "bob@example.com" || user.IsSuper {
		t.Fatalf("注册失败: %+v %v", user, err)
	}
	if _, ok := ws.items["u-bob"]; !ok || len(mem.byUser[user.ID]) != 1 {
		t.Fatalf("应创建并关联个人工作空间: %v %v", ws.items, mem.byUser)
	}
	if mem.roles[user.ID] != domain.RoleAdmin {
		t.Fatalf("创建者应为个人空间管理员: %v", mem.roles)
	}
	if len(users.items) != 1 {
		t.Fatal("应只创建一个用户")
	}
}

func TestRegisterExistingUserLoginsDirectly(t *testing.T) {
	ctx := context.Background()
	uc, users, _, ml, _, _ := newRegisterFixture()
	_, _ = users.CreateWithEmail(ctx, "amy", "amy", "amy@example.com", "x", "t")

	if err := uc.SendCode(ctx, "amy@example.com"); err != nil {
		t.Fatal(err)
	}
	res, err := uc.VerifyCode(ctx, "amy@example.com", sixDigits.FindString(ml.lastText))
	if err != nil || res.IsNewUser || res.User == nil || res.User.Username != "amy" {
		t.Fatalf("老用户应直接登录: %+v %v", res, err)
	}
}

func TestRegisterCodeRules(t *testing.T) {
	ctx := context.Background()
	uc, _, _, ml, _, _ := newRegisterFixture()

	if statusOf(uc.SendCode(ctx, "not-an-email")) != 400 {
		t.Fatal("非法邮箱应 400")
	}
	if err := uc.SendCode(ctx, "c@example.com"); err != nil {
		t.Fatal(err)
	}
	if statusOf(uc.SendCode(ctx, "c@example.com")) != 429 {
		t.Fatal("冷却期内重发应 429")
	}
	// 连续错误 5 次后，即使输入正确也被拒绝
	for i := 0; i < codeMaxAttempts; i++ {
		if _, err := uc.VerifyCode(ctx, "c@example.com", "000000x"); statusOf(err) != 400 {
			t.Fatalf("错误验证码应 400: %v", err)
		}
	}
	if _, err := uc.VerifyCode(ctx, "c@example.com", sixDigits.FindString(ml.lastText)); statusOf(err) != 400 {
		t.Fatal("错误次数耗尽后应拒绝")
	}
	// 过期
	uc2, _, codes2, ml2, _, _ := newRegisterFixture()
	_ = uc2.SendCode(ctx, "d@example.com")
	codes2.items[0].ExpiresAt = time.Now().Add(-time.Second)
	if _, err := uc2.VerifyCode(ctx, "d@example.com", sixDigits.FindString(ml2.lastText)); statusOf(err) != 400 {
		t.Fatal("过期验证码应 400")
	}
}

func TestCompleteRejectsBadTokenAndSessionToken(t *testing.T) {
	ctx := context.Background()
	uc, _, _, _, _, _ := newRegisterFixture()
	if _, err := uc.Complete(ctx, "garbage", "bob", "password123"); statusOf(err) != 400 {
		t.Fatal("伪造凭证应 400")
	}
	// 普通登录会话令牌不能当注册凭证
	sessionTok := session.NewSigner("test-secret-test-secret-test-secret").Issue("admin", time.Minute)
	if _, err := uc.Complete(ctx, sessionTok, "bob", "password123"); statusOf(err) != 400 {
		t.Fatal("会话令牌不应被接受为注册凭证")
	}
}
