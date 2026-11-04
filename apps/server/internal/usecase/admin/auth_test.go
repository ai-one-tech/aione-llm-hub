package admin

import (
	"context"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
)

type fakeUsers struct {
	items  map[int64]*domain.AdminUser
	nextID int64
}

func newFakeUsers() *fakeUsers { return &fakeUsers{items: map[int64]*domain.AdminUser{}} }

func (f *fakeUsers) List(context.Context) ([]domain.AdminUser, error) {
	var out []domain.AdminUser
	for _, u := range f.items {
		out = append(out, *u)
	}
	return out, nil
}
func (f *fakeUsers) Get(_ context.Context, id int64) (*domain.AdminUser, error) {
	if u, ok := f.items[id]; ok {
		c := *u
		return &c, nil
	}
	return nil, domain.ErrNotFound
}
func (f *fakeUsers) GetByUsername(_ context.Context, name string) (*domain.AdminUser, error) {
	for _, u := range f.items {
		if u.Username == name {
			c := *u
			return &c, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (f *fakeUsers) GetByEmail(_ context.Context, email string) (*domain.AdminUser, error) {
	for _, u := range f.items {
		if u.Email == email {
			c := *u
			return &c, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (f *fakeUsers) CreateWithEmail(ctx context.Context, username, displayName, email, hash, by string) (*domain.AdminUser, error) {
	for _, u := range f.items {
		if u.Email == email {
			return nil, domain.ErrConflict
		}
	}
	u, err := f.Create(ctx, username, displayName, hash, by, false)
	if err != nil {
		return nil, err
	}
	f.items[u.ID].Email = email
	u.Email = email
	return u, nil
}
func (f *fakeUsers) Count(context.Context) (int64, error) { return int64(len(f.items)), nil }
func (f *fakeUsers) CountActive(context.Context) (int64, error) {
	var n int64
	for _, u := range f.items {
		if u.Status == domain.StatusActive {
			n++
		}
	}
	return n, nil
}
func (f *fakeUsers) Create(_ context.Context, username, displayName, hash, by string, isSuper bool) (*domain.AdminUser, error) {
	for _, u := range f.items {
		if u.Username == username {
			return nil, domain.ErrConflict
		}
	}
	f.nextID++
	u := &domain.AdminUser{ID: f.nextID, Username: username, DisplayName: displayName, PasswordHash: hash,
		IsSuper: isSuper, Status: domain.StatusActive, CreatedBy: by, CreatedAt: time.Now()}
	f.items[u.ID] = u
	c := *u
	return &c, nil
}
func (f *fakeUsers) Update(_ context.Context, id int64, displayName string) (*domain.AdminUser, error) {
	u, ok := f.items[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	u.DisplayName = displayName
	c := *u
	return &c, nil
}
func (f *fakeUsers) SetPassword(_ context.Context, id int64, hash string) error {
	u, ok := f.items[id]
	if !ok {
		return domain.ErrNotFound
	}
	u.PasswordHash = hash
	return nil
}
func (f *fakeUsers) SetStatus(_ context.Context, id int64, status string) error {
	u, ok := f.items[id]
	if !ok {
		return domain.ErrNotFound
	}
	u.Status = status
	return nil
}
func (f *fakeUsers) Delete(_ context.Context, id int64) error {
	if _, ok := f.items[id]; !ok {
		return domain.ErrNotFound
	}
	delete(f.items, id)
	return nil
}
func (f *fakeUsers) TouchLogin(context.Context, int64) error { return nil }

func statusOf(err error) int {
	if err == nil {
		return 0
	}
	return apperr.As(err).Status
}

func TestBootstrapAndLogin(t *testing.T) {
	ctx := context.Background()
	repo := newFakeUsers()
	auth := NewAuthUsecase(repo)

	pw, created, err := auth.EnsureBootstrap(ctx, "")
	if err != nil || !created || len(pw) != 16 {
		t.Fatalf("首次应创建初始管理员: pw=%q created=%v err=%v", pw, created, err)
	}
	if _, created, _ := auth.EnsureBootstrap(ctx, ""); created {
		t.Fatal("已有用户不应重复创建")
	}
	if u, err := auth.Login(ctx, BootstrapUsername, pw); err != nil || !u.IsSuper {
		t.Fatal("正确凭据应成功")
	}
	if statusOf(login(auth, ctx, BootstrapUsername, "bad")) != 401 || statusOf(login(auth, ctx, "nobody", pw)) != 401 {
		t.Fatal("错误凭据应 401")
	}
	if _, err := auth.CheckActive(ctx, BootstrapUsername); err != nil {
		t.Fatal("启用用户会话应有效")
	}
	repo.items[1].Status = domain.StatusDisabled
	if statusOf(login(auth, ctx, BootstrapUsername, pw)) != 403 {
		t.Fatal("停用用户登录应 403")
	}
	_, errDisabled := auth.CheckActive(ctx, BootstrapUsername)
	_, errGone := auth.CheckActive(ctx, "gone")
	if statusOf(errDisabled) != 401 || statusOf(errGone) != 401 {
		t.Fatal("停用/不存在用户会话应失效")
	}
}

func TestUserCreateValidation(t *testing.T) {
	ctx := reqctx.WithOperator(context.Background(), "root")
	u := NewUserUsecase(newFakeUsers())
	for _, c := range []struct{ name, display, pw string }{
		{"a", "张三", "password1"},        // 用户名过短
		{"bad name", "张三", "password1"}, // 含空格
		{"zhangsan", " ", "password1"},  // 姓名为空
		{"zhangsan", "张三", "short"},     // 密码过短
	} {
		if statusOf(func() error { _, err := u.Create(ctx, c.name, c.display, c.pw); return err }()) != 400 {
			t.Fatalf("应 400: %+v", c)
		}
	}
	got, err := u.Create(ctx, "zhangsan", "张三", "password1")
	if err != nil || got.CreatedBy != "root" || bcrypt.CompareHashAndPassword([]byte(got.PasswordHash), []byte("password1")) != nil {
		t.Fatalf("创建失败: %+v %v", got, err)
	}
	if _, err := u.Create(ctx, "zhangsan", "李四", "password1"); statusOf(err) != 409 {
		t.Fatalf("重名应 409: %v", err)
	}
}

func TestUserRemovalGuards(t *testing.T) {
	repo := newFakeUsers()
	u := NewUserUsecase(repo)
	ctx := reqctx.WithOperator(context.Background(), "root")
	root, _ := u.Create(ctx, "root", "根", "password1")
	other, _ := u.Create(ctx, "other", "他", "password1")

	if statusOf(u.Delete(ctx, root.ID)) != 409 || statusOf(u.SetStatus(ctx, root.ID, "disabled")) != 409 {
		t.Fatal("不能停用/删除自己")
	}
	// other 以 root 之外的身份操作 root：此时仍有两个启用用户，允许
	otherCtx := reqctx.WithOperator(context.Background(), "other")
	if err := u.SetStatus(otherCtx, root.ID, "disabled"); err != nil {
		t.Fatalf("应允许: %v", err)
	}
	// 现在只剩 other 一个启用用户；root 已停用，再由 root(停用态仍可能持有会话) 删除 other 须被拦截
	if err := u.Delete(ctx, other.ID); statusOf(err) != 409 {
		t.Fatalf("最后一个启用用户不可删除: %v", err)
	}
	if err := u.Delete(otherCtx, root.ID); err != nil {
		t.Fatalf("删除已停用用户应允许: %v", err)
	}
	if err := u.Delete(ctx, 999); statusOf(err) != 404 {
		t.Fatalf("不存在应 404: %v", err)
	}
	if err := u.ResetPassword(ctx, other.ID, "short"); statusOf(err) != 400 {
		t.Fatalf("弱密码应 400: %v", err)
	}
	if err := u.ResetPassword(ctx, other.ID, "newpassword"); err != nil {
		t.Fatal(err)
	}
}

func login(a *AuthUsecase, ctx context.Context, user, pw string) error {
	_, err := a.Login(ctx, user, pw)
	return err
}

func TestLoginByEmail(t *testing.T) {
	ctx := context.Background()
	users := newFakeUsers()
	auth := NewAuthUsecase(users)
	hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	u, _ := users.CreateWithEmail(ctx, "amy", "amy", "amy@example.com", string(hash), "t")

	got, err := auth.Login(ctx, " Amy@Example.com ", "password123")
	if err != nil || got.ID != u.ID || got.Username != "amy" {
		t.Fatalf("邮箱应可登录并返回真实用户名: %+v %v", got, err)
	}
	if got, err := auth.Login(ctx, "amy", "password123"); err != nil || got.ID != u.ID {
		t.Fatalf("用户名仍可登录: %v", err)
	}
	if statusOf(login(auth, ctx, "amy@example.com", "bad")) != 401 || statusOf(login(auth, ctx, "no@example.com", "password123")) != 401 {
		t.Fatal("错误凭据应 401")
	}
}
