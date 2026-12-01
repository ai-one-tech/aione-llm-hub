package config

import (
	"strings"
	"testing"
)

func baseEnv(t *testing.T) {
	t.Setenv("APP_ENV", "local-dev")
	t.Setenv("ENV_DIR", t.TempDir()) // 无配置文件，仅用环境变量
	t.Setenv("DATABASE_URL", "postgres://u:p@127.0.0.1/db")
	t.Setenv("SESSION_SECRET", "s")
}

func TestLoadDefaults(t *testing.T) {
	baseEnv(t)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.SessionTTLHours != 12 || c.LogQueueSize != 10000 || c.MaxRequestBodyBytes != 64<<20 {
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

func TestLoadSetupModeWithoutDatabase(t *testing.T) {
	t.Setenv("APP_ENV", "prod")
	t.Setenv("ENV_DIR", t.TempDir())
	t.Setenv("DATABASE_URL", "")
	t.Setenv("SESSION_SECRET", "")
	c, err := Load()
	if err != nil {
		t.Fatalf("安装模式不应要求数据库与会话密钥: %v", err)
	}
	if !c.SetupMode {
		t.Fatal("无连接串应为安装模式")
	}
}

func TestLoadNormalModeRequiresSessionSecret(t *testing.T) {
	t.Setenv("APP_ENV", "local-dev")
	t.Setenv("ENV_DIR", t.TempDir())
	t.Setenv("DATABASE_URL", "postgres://u:p@127.0.0.1/db")
	t.Setenv("SESSION_SECRET", "")
	t.Setenv("SETUP_COMPLETED", "true")
	if _, err := Load(); err == nil {
		t.Fatal("正常模式缺少会话密钥应报错")
	}
	t.Setenv("SESSION_SECRET", "s")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.SetupMode {
		t.Fatal("SETUP_COMPLETED=true 应为正常模式")
	}
}

func TestLoadSetupOptions(t *testing.T) {
	baseEnv(t)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.AutoMigrate || c.CookieSecure || c.SetupToken != "" || c.SetupLocalDatabaseURL != DefaultLocalDatabaseURL {
		t.Fatalf("local-dev 默认值不符: %+v", c)
	}
	t.Setenv("AUTO_MIGRATE", "true")
	t.Setenv("COOKIE_SECURE", "true")
	t.Setenv("SETUP_TOKEN", "tok")
	t.Setenv("SETUP_LOCAL_DATABASE_URL", "postgres://a:b@pg:5432/x")
	c, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if !c.AutoMigrate || !c.CookieSecure || c.SetupToken != "tok" || c.SetupLocalDatabaseURL != "postgres://a:b@pg:5432/x" {
		t.Fatalf("环境变量未生效: %+v", c)
	}
	t.Setenv("AUTO_MIGRATE", "abc")
	if _, err := Load(); err == nil {
		t.Fatal("非法布尔值应报错")
	}
}

func TestCookieSecureDefaultByEnv(t *testing.T) {
	for env, want := range map[string]bool{"prod": true, "uat": true, "local-dev": false, "local-prod": false} {
		t.Setenv("APP_ENV", env)
		t.Setenv("ENV_DIR", t.TempDir())
		t.Setenv("DATABASE_URL", "postgres://u:p@127.0.0.1/db")
		t.Setenv("SESSION_SECRET", "s")
		t.Setenv("CONFIRM_PROD", "true")
		c, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if c.CookieSecure != want {
			t.Fatalf("%s: CookieSecure=%v, 期望 %v", env, c.CookieSecure, want)
		}
	}
	t.Setenv("APP_ENV", "prod")
	t.Setenv("COOKIE_SECURE", "false")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.CookieSecure {
		t.Fatal("显式 false 应覆盖默认推导")
	}
}

func TestLogValueHidesSetupSecrets(t *testing.T) {
	baseEnv(t)
	t.Setenv("SETUP_TOKEN", "super-secret-token")
	t.Setenv("SETUP_LOCAL_DATABASE_URL", "postgres://a:pw123456@pg:5432/x")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	out := c.LogValue().String()
	if strings.Contains(out, "super-secret-token") || strings.Contains(out, "pw123456") {
		t.Fatalf("日志不应包含令牌与连接串: %s", out)
	}
}

func TestSetupModeOnlyDependsOnSetupCompleted(t *testing.T) {
	baseEnv(t) // 已配置数据库连接串与会话密钥，但未设置 SETUP_COMPLETED
	c, err := Load()
	if err != nil || !c.SetupMode {
		t.Fatalf("未设置 SETUP_COMPLETED 应视为 false（安装模式），不因有连接串而变化: %v", err)
	}
	if c.DatabaseURL == "" {
		t.Fatal("安装模式下已配置的连接串应保留，用于页面回填")
	}
	t.Setenv("SETUP_COMPLETED", "false")
	if c, err = Load(); err != nil || !c.SetupMode {
		t.Fatalf("显式 false 应为安装模式: %v", err)
	}
	t.Setenv("SETUP_COMPLETED", "true")
	if c, err = Load(); err != nil || c.SetupMode {
		t.Fatalf("显式 true 应为正常模式: %v", err)
	}
	t.Setenv("SETUP_COMPLETED", "abc")
	if _, err = Load(); err == nil {
		t.Fatal("非法布尔值应报错")
	}
}

func TestSetupCompletedTrueRequiresDatabase(t *testing.T) {
	t.Setenv("APP_ENV", "local-dev")
	t.Setenv("ENV_DIR", t.TempDir())
	t.Setenv("DATABASE_URL", "")
	t.Setenv("SETUP_COMPLETED", "true")
	if _, err := Load(); err == nil {
		t.Fatal("SETUP_COMPLETED=true 缺少连接串应报错")
	}
}

func TestSetupCompletedHiddenFromSettingsList(t *testing.T) {
	baseEnv(t)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range c.Settings.List() {
		if v.Key == "SETUP_COMPLETED" {
			t.Fatal("SETUP_COMPLETED 不应出现在系统设置页")
		}
	}
	if err := c.Settings.Save(map[string]string{"SETUP_COMPLETED": "true"}); err != nil {
		t.Fatalf("服务内部应可保存该键: %v", err)
	}
	if !c.Settings.LockedByEnv("DATABASE_URL") || c.Settings.LockedByEnv("SETUP_COMPLETED") {
		t.Fatal("LockedByEnv 判定不符")
	}
}

func TestLoadCORSAllowedOrigins(t *testing.T) {
	baseEnv(t)
	c, err := Load()
	if err != nil || len(c.CORSAllowedOrigins) != 0 {
		t.Fatalf("默认应不启用: %v %v", c.CORSAllowedOrigins, err)
	}

	t.Setenv("CORS_ALLOWED_ORIGINS", " HTTPS://App.Example.com/ , http://192.168.1.227:8082 ,, ")
	c, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"https://app.example.com", "http://192.168.1.227:8082"}
	if len(c.CORSAllowedOrigins) != 2 || c.CORSAllowedOrigins[0] != want[0] || c.CORSAllowedOrigins[1] != want[1] {
		t.Fatalf("规范化结果不符: %v", c.CORSAllowedOrigins)
	}
}

func TestLoadCORSAllowedOriginsRejectsUnsafe(t *testing.T) {
	for _, bad := range []string{"a.com", "ftp://a.com", "https://a.com/path", "https://u:p@a.com", "https://a.com?x=1"} {
		baseEnv(t)
		t.Setenv("CORS_ALLOWED_ORIGINS", bad)
		if _, err := Load(); err == nil {
			t.Fatalf("期望拒绝 %q", bad)
		}
	}
}

func TestLoadCORSAllowedOriginsWildcard(t *testing.T) {
	for _, v := range []string{"*", "https://a.com, *"} {
		baseEnv(t)
		t.Setenv("CORS_ALLOWED_ORIGINS", v)
		c, err := Load()
		if err != nil || len(c.CORSAllowedOrigins) != 1 || c.CORSAllowedOrigins[0] != "*" {
			t.Fatalf("%q => %v %v", v, c.CORSAllowedOrigins, err)
		}
	}
}
