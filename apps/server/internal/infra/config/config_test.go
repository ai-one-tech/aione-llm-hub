package config

import "testing"

func baseEnv(t *testing.T) {
	t.Setenv("APP_ENV", "local-dev")
	t.Setenv("ENV_DIR", t.TempDir()) // 无配置文件，仅用环境变量
	t.Setenv("DATABASE_URL", "postgres://u:p@127.0.0.1/db")
	t.Setenv("SESSION_SECRET", "s")
	t.Setenv("ADMIN_ACCOUNTS", `[{"username":"a","password_hash":"h"}]`)
}

func TestLoadDefaults(t *testing.T) {
	baseEnv(t)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.SessionTTLHours != 12 || c.LogQueueSize != 10000 || c.MaxRequestBodyBytes != 1<<20 {
		t.Fatalf("默认值不符: %+v", c)
	}
}

func TestLoadInvalid(t *testing.T) {
	baseEnv(t)
	t.Setenv("LOG_QUEUE_SIZE", "abc")
	if _, err := Load(); err == nil {
		t.Fatal("期望非法整数报错")
	}
	t.Setenv("LOG_QUEUE_SIZE", "0")
	if _, err := Load(); err == nil {
		t.Fatal("期望 0 报错")
	}
}

func TestLoadEvalLimits(t *testing.T) {
	baseEnv(t)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.EvalMaxItems != 500 || c.EvalMaxConcurrency != 8 || c.EvalMaxCalls != 5000 || c.EvalMaxCandidates != 3 {
		t.Fatalf("评测默认值不符: %+v", c)
	}
	t.Setenv("EVAL_MAX_CONCURRENCY", "0")
	if _, err := Load(); err == nil {
		t.Fatal("期望 0 报错")
	}
}
