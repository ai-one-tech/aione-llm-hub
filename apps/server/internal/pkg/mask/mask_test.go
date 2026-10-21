package mask

import "testing"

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
		"postgres://app:s3cret@db-prod.example.com:5432/hub": "postgres://app:******@db***om:5432/hub",
		"postgres://app@db-prod.example.com/hub":             "postgres://app@db***om/hub",
		"postgres://u:p@127.0.0.1:5432/db?sslmode=disable":   "postgres://u:******@12***.1:5432/db?sslmode=disable",
		"postgres://u:p@db:5432/x":                           "postgres://u:******@***:5432/x",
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
	if !HasURLPlaceholder("postgres://app:pw@db***om:5432/hub") {
		t.Error("host 占位应被识别")
	}
	if HasURLPlaceholder("postgres://app:newpw@db-new.example.com:5432/hub") {
		t.Error("完整连接串不应被识别为占位")
	}
	if !HasSecretPlaceholder("ab****op") || HasSecretPlaceholder("abcdefghijklmnop") {
		t.Error("Secret 占位识别错误")
	}
}
