package admin

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

var usernameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.@-]{1,62}$`)

const (
	minPasswordLen = 8
	maxPasswordLen = 72 // bcrypt 只取前 72 字节
)

// UserUsecase 管理端用户管理用例。
type UserUsecase struct {
	repo port.AdminUserRepository
}

func NewUserUsecase(repo port.AdminUserRepository) *UserUsecase {
	return &UserUsecase{repo: repo}
}

func validPassword(pw string) error {
	if len(pw) < minPasswordLen || len(pw) > maxPasswordLen {
		return apperr.BadRequest("密码长度需为 8~72 位")
	}
	return nil
}

func userErr(err error) error {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return apperr.NotFound("用户不存在")
	case errors.Is(err, domain.ErrConflict):
		return apperr.Conflict("用户名已存在")
	default:
		return apperr.Internal(err)
	}
}

func (u *UserUsecase) List(ctx context.Context) ([]domain.AdminUser, error) {
	items, err := u.repo.List(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return items, nil
}

func (u *UserUsecase) Create(ctx context.Context, username, displayName, password string) (*domain.AdminUser, error) {
	username, displayName = strings.TrimSpace(username), strings.TrimSpace(displayName)
	if !usernameRe.MatchString(username) {
		return nil, apperr.BadRequest("用户名需为 2~63 位字母、数字、下划线、点、@ 或连字符，且以字母或数字开头")
	}
	if displayName == "" {
		return nil, apperr.BadRequest("姓名不能为空")
	}
	if err := validPassword(password); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	user, err := u.repo.Create(ctx, username, displayName, string(hash), reqctx.Operator(ctx), false)
	if err != nil {
		return nil, userErr(err)
	}
	return user, nil
}

func (u *UserUsecase) Update(ctx context.Context, id int64, displayName string) (*domain.AdminUser, error) {
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		return nil, apperr.BadRequest("姓名不能为空")
	}
	user, err := u.repo.Update(ctx, id, displayName)
	if err != nil {
		return nil, userErr(err)
	}
	return user, nil
}

// ResetPassword 重置指定用户密码（含自己）。
func (u *UserUsecase) ResetPassword(ctx context.Context, id int64, password string) error {
	if err := validPassword(password); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return apperr.Internal(err)
	}
	if err := u.repo.SetPassword(ctx, id, string(hash)); err != nil {
		return userErr(err)
	}
	return nil
}

func (u *UserUsecase) SetStatus(ctx context.Context, id int64, status string) error {
	if status != domain.StatusActive && status != domain.StatusDisabled {
		return apperr.BadRequest("status 仅支持 active / disabled")
	}
	if status == domain.StatusDisabled {
		if err := u.guardRemoval(ctx, id, "停用"); err != nil {
			return err
		}
	}
	if err := u.repo.SetStatus(ctx, id, status); err != nil {
		return userErr(err)
	}
	return nil
}

func (u *UserUsecase) Delete(ctx context.Context, id int64) error {
	if err := u.guardRemoval(ctx, id, "删除"); err != nil {
		return err
	}
	if err := u.repo.Delete(ctx, id); err != nil {
		return userErr(err)
	}
	return nil
}

// guardRemoval 停用/删除前的保护：不能操作自己，且至少保留一个启用的用户，避免把自己锁在系统外。
func (u *UserUsecase) guardRemoval(ctx context.Context, id int64, verb string) error {
	user, err := u.repo.Get(ctx, id)
	if err != nil {
		return userErr(err)
	}
	if user.IsSuper {
		return apperr.Conflict("超级管理员不能" + verb)
	}
	if user.Username == reqctx.Operator(ctx) {
		return apperr.Conflict("不能" + verb + "当前登录的用户")
	}
	if user.Status != domain.StatusActive {
		return nil
	}
	n, err := u.repo.CountActive(ctx)
	if err != nil {
		return apperr.Internal(err)
	}
	if n <= 1 {
		return apperr.Conflict("至少需要保留一个启用的用户")
	}
	return nil
}

// ValidateCredentials 校验管理员用户名与密码的格式（与用户管理一致），供首次安装向导复用。
func ValidateCredentials(username, password string) error {
	if !usernameRe.MatchString(username) {
		return apperr.BadRequest("用户名需以字母或数字开头，仅含字母、数字及 _ . @ -，长度 2~63")
	}
	return validPassword(password)
}
