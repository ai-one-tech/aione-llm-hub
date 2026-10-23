package session

import (
	"testing"
	"time"
)

func TestIssueVerify(t *testing.T) {
	s := NewSigner("secret")
	tok := s.Issue("admin", time.Hour)
	if u, err := s.Verify(tok); err != nil || u != "admin" {
		t.Fatalf("u=%s err=%v", u, err)
	}
}

func TestTamperedAndExpired(t *testing.T) {
	s := NewSigner("secret")
	tok := s.Issue("admin", time.Hour)
	if _, err := s.Verify(tok + "x"); err == nil {
		t.Fatal("篡改签名应失败")
	}
	if _, err := NewSigner("other").Verify(tok); err == nil {
		t.Fatal("不同密钥应失败")
	}
	exp := s.Issue("admin", -time.Second)
	if _, err := s.Verify(exp); err == nil {
		t.Fatal("过期应失败")
	}
}
