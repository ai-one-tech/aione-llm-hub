package admin

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/port"
)

// BootstrapUsername 首次启动（用户表为空）时自动创建的管理员用户名。
const BootstrapUsername = "admin"

// dummyHash 用户不存在时仍做一次等量 bcrypt 比较，降低用户名枚举风险。
const dummyHash = "$2a$10$7EqJtq98hPqEX7fNZaFWoOa5G0v8ZQ9m5q9Qm5uQ0Z1o3m0b8Qe4W"

// AuthUsecase 管理端登录用例；账号存于 admin_user 表。
type AuthUsecase struct {
	repo port.AdminUserRepository
}

func NewAuthUsecase(repo port.AdminUserRepository) *AuthUsecase {
	return &AuthUsecase{repo: repo}
}

// Login 校验凭据并返回该用户。identifier 可为用户名或邮箱（先按用户名查，未命中且含 @ 时再按邮箱查）；
// 不区分「用户不存在」与「密码错误」，停用状态仅在密码正确后提示。
func (u *AuthUsecase) Login(ctx context.Context, identifier, password string) (*domain.AdminUser, error) {
	identifier = strings.TrimSpace(identifier)
	user, err := u.repo.GetByUsername(ctx, identifier)
	if errors.Is(err, domain.ErrNotFound) && strings.Contains(identifier, "@") {
		user, err = u.repo.GetByEmail(ctx, strings.ToLower(identifier))
	}
	if errors.Is(err, domain.ErrNotFound) {
		_ = bcrypt.CompareHashAndPassword([]byte(dummyHash), []byte(password))
		return nil, apperr.Unauthorized("用户名或密码错误")
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return nil, apperr.Unauthorized("用户名或密码错误")
	}
	if user.Status != domain.StatusActive {
		return nil, apperr.Forbidden("账号已停用")
	}
	_ = u.repo.TouchLogin(ctx, user.ID) // 最近登录时间仅作展示，失败不影响登录
	return user, nil
}

// CheckActive 校验会话对应的用户仍存在且启用（删除/停用后已签发的会话立即失效），并返回该用户。
func (u *AuthUsecase) CheckActive(ctx context.Context, username string) (*domain.AdminUser, error) {
	user, err := u.repo.GetByUsername(ctx, username)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, apperr.Unauthorized("会话无效或已过期")
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if user.Status != domain.StatusActive {
		return nil, apperr.Unauthorized("账号已停用")
	}
	return user, nil
}

// EnsureBootstrap 用户表为空时创建初始管理员 admin（超级管理员）；已有用户则不做任何事。
// fixedPassword 非空时作为初始密码（仅供本地开发），为空则生成随机密码并返回，由调用方输出一次。
func (u *AuthUsecase) EnsureBootstrap(ctx context.Context, fixedPassword string) (password string, created bool, err error) {
	n, err := u.repo.Count(ctx)
	if err != nil {
		return "", false, err
	}
	if n > 0 {
		return "", false, nil
	}
	pw := fixedPassword
	if pw == "" {
		if pw, err = randomPassword(); err != nil {
			return "", false, err
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return "", false, err
	}
	if _, err := u.repo.Create(ctx, BootstrapUsername, "管理员", string(hash), "system", true); err != nil {
		if errors.Is(err, domain.ErrConflict) { // 多实例同时启动，别的实例已创建
			return "", false, nil
		}
		return "", false, err
	}
	return pw, true, nil
}

func randomPassword() (string, error) {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b), nil // 16 位
}

// ChangePassword 本人修改密码：需校验旧密码。
func (u *AuthUsecase) ChangePassword(ctx context.Context, id int64, oldPassword, newPassword string) error {
	if err := validPassword(newPassword); err != nil {
		return err
	}
	user, err := u.repo.Get(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return apperr.Unauthorized("会话无效或已过期")
	}
	if err != nil {
		return apperr.Internal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassword)) != nil {
		return apperr.BadRequest("旧密码不正确")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return apperr.Internal(err)
	}
	if err := u.repo.SetPassword(ctx, id, string(hash)); err != nil {
		return apperr.Internal(err)
	}
	return nil
}
