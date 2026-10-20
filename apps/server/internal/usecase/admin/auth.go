package admin

import (
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"

	"aione-llm-hub/server/internal/pkg/apperr"
)

// Account 管理端账号（密码为 bcrypt 哈希）。
type Account struct {
	Username     string
	PasswordHash string
}

// AuthUsecase 管理端登录用例；账号来自环境配置，不设用户表。
type AuthUsecase struct {
	accounts map[string]string
}

// NewAuthUsecase 校验账号配置：至少一个账号、用户名非空且唯一、哈希可识别，否则返回错误（启动失败）。
func NewAuthUsecase(accounts []Account) (*AuthUsecase, error) {
	if len(accounts) == 0 {
		return nil, errors.New("未配置管理端账号")
	}
	m := make(map[string]string, len(accounts))
	for _, a := range accounts {
		if a.Username == "" {
			return nil, errors.New("管理端账号用户名不能为空")
		}
		if _, dup := m[a.Username]; dup {
			return nil, fmt.Errorf("管理端账号 %q 重复", a.Username)
		}
		if _, err := bcrypt.Cost([]byte(a.PasswordHash)); err != nil {
			return nil, fmt.Errorf("账号 %q 的密码哈希无法识别（需 bcrypt）: %w", a.Username, err)
		}
		m[a.Username] = a.PasswordHash
	}
	return &AuthUsecase{accounts: m}, nil
}

// Login 校验凭据；不区分「用户不存在」与「密码错误」。
func (u *AuthUsecase) Login(username, password string) error {
	hash, ok := u.accounts[username]
	if !ok {
		// 消耗等量时间，降低用户名枚举风险
		_ = bcrypt.CompareHashAndPassword([]byte("$2a$10$7EqJtq98hPqEX7fNZaFWoOa5G0v8ZQ9m5q9Qm5uQ0Z1o3m0b8Qe4W"), []byte(password))
		return apperr.Unauthorized("用户名或密码错误")
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return apperr.Unauthorized("用户名或密码错误")
	}
	return nil
}
