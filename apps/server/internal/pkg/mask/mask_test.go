package mask

import (
	"errors"
	"strings"
	"testing"
)

func TestSecret(t *testing.T) {
	cases := map[string]string{
		"abcdefghijklmnop": "ab****op",
		"abcdefghi":        "ab****hi",
		"abcdefgh":         "****",
		"":                 "****",
	}
	for in, want := range cases {
		if got := Secret(in); got != want {
			t.Errorf("Secret(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestDatabaseURL(t *testing.T) {
	cases := map[string]string{
		"postgres://app:s3cret@db-prod.example.com:5432/hub": "postgres://app:******@db-prod.example.com:5432/hub",
		"postgres://app@db-prod.example.com/hub":             "postgres://app@db-prod.example.com/hub",
		"postgres://u:p@127.0.0.1:5432/db?sslmode=disable":   "postgres://u:******@127.0.0.1:5432/db?sslmode=disable",
		"postgres://u:p@db:5432/x":                           "postgres://u:******@db:5432/x",
		"host=a password=b":                                  "****",
		"not a url":                                          "****",
	}
	for in, want := range cases {
		if got := DatabaseURL(in); got != want {
			t.Errorf("DatabaseURL(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestPlaceholder(t *testing.T) {
	if !HasURLPlaceholder("postgres://app:******@db-new:5432/hub") {
		t.Error("密码占位应被识别")
	}
	if !HasURLPlaceholder("postgres://app:pw@db:5432/hub?password=******") {
		t.Error("host 占位应被识别")
	}
	if HasURLPlaceholder("postgres://app:newpw@db-new.example.com:5432/hub") {
		t.Error("完整连接串不应被识别为占位")
	}
	if !HasSecretPlaceholder("ab****op") || HasSecretPlaceholder("abcdefghijklmnop") {
		t.Error("Secret 占位识别错误")
	}
}

func TestRedactError(t *testing.T) {
	err := errors.New(`failed to connect to host=db user=app password=Pa$$w0rd: dial error postgres://app:Pa$$w0rd@db:5432/x`)
	got := RedactError(err, "Pa$$w0rd")
	if strings.Contains(got, "Pa$$w0rd") {
		t.Fatalf("不应包含密码: %s", got)
	}
	if RedactError(nil) != "" {
		t.Fatal("nil 应返回空串")
	}
	if !strings.Contains(RedactError(errors.New("连接被拒绝")), "连接被拒绝") {
		t.Fatal("无敏感内容应保持原样")
	}
}
