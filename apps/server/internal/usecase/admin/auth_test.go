package admin

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestLogin(t *testing.T) {
	h, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.MinCost)
	u, err := NewAuthUsecase([]Account{{"admin", string(h)}})
	if err != nil {
		t.Fatal(err)
	}
	if u.Login("admin", "pw") != nil {
		t.Fatal("正确凭据应成功")
	}
	if u.Login("admin", "bad") == nil || u.Login("nobody", "pw") == nil {
		t.Fatal("错误凭据应失败")
	}
}

func TestNewAuthUsecaseInvalid(t *testing.T) {
	if _, err := NewAuthUsecase(nil); err == nil {
		t.Fatal("空账号应失败")
	}
	if _, err := NewAuthUsecase([]Account{{"a", "placeholder"}}); err == nil {
		t.Fatal("无法识别的哈希应失败")
	}
}
