package config

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"aione-llm-hub/server/internal/usecase/port"
)

func loadWith(t *testing.T, dotenv, override string) *Config {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APP_ENV", "local-dev")
	t.Setenv("ENV_DIR", dir)
	t.Setenv("DATABASE_URL", "postgres://u:p@127.0.0.1/db")
	t.Setenv("SESSION_SECRET", "0123456789abcdef")
	if dotenv != "" {
		must(t, os.WriteFile(filepath.Join(dir, ".env.local-dev"), []byte(dotenv), 0o600))
	}
	if override != "" {
		must(t, os.WriteFile(filepath.Join(dir, "settings.local-dev.json"), []byte(override), 0o600))
	}
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func find(t *testing.T, s *Store, key string) port.SettingValue {
	t.Helper()
	for _, v := range s.List() {
		if v.Key == key {
			return v
		}
	}
	t.Fatalf("未找到 %s", key)
	return port.SettingValue{}
}

func TestPriorityOverrideBeatsDotenv(t *testing.T) {
	c := loadWith(t, "LOG_LEVEL=info\nLOG_QUEUE_SIZE=500\n", `{"LOG_LEVEL":"debug"}`)
	if c.LogLevel != "debug" {
		t.Fatalf("覆盖文件应优先于 .env: %s", c.LogLevel)
	}
	if v := find(t, c.Settings, "LOG_LEVEL"); v.Source != port.SourceFile || v.Locked {
		t.Fatalf("来源应为 file: %+v", v)
	}
	if v := find(t, c.Settings, "LOG_QUEUE_SIZE"); v.Source != port.SourceDotenv || c.LogQueueSize != 500 {
		t.Fatalf("来源应为 dotenv: %+v", v)
	}
	if v := find(t, c.Settings, "DB_MAX_CONNS"); v.Source != port.SourceDefault || v.Value != "10" {
		t.Fatalf("应为默认值: %+v", v)
	}
}

func TestPriorityEnvBeatsOverride(t *testing.T) {
	t.Setenv("LOG_LEVEL", "warn")
	c := loadWith(t, "", `{"LOG_LEVEL":"debug"}`)
	if c.LogLevel != "warn" {
		t.Fatalf("环境变量应最优先: %s", c.LogLevel)
	}
	if v := find(t, c.Settings, "LOG_LEVEL"); v.Source != port.SourceEnv || !v.Locked {
		t.Fatalf("应被锁定: %+v", v)
	}
	if err := c.Settings.Save(map[string]string{"LOG_LEVEL": "debug"}); err == nil {
		t.Fatal("环境变量锁定的键不应可保存")
	}
}

func TestOverrideFileInvalidAndReadOnlyIgnored(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APP_ENV", "local-dev")
	t.Setenv("ENV_DIR", dir)
	must(t, os.WriteFile(filepath.Join(dir, "settings.local-dev.json"), []byte("{bad"), 0o600))
	if _, err := Load(); err == nil {
		t.Fatal("非法 JSON 应报错")
	}
	c := loadWith(t, "", `{"MIGRATIONS_DIR":"/evil"}`)
	if c.MigrationsDir != "migrations" {
		t.Fatalf("只读键不应被覆盖文件改写: %s", c.MigrationsDir)
	}
}

func TestSaveMergeAtomicAndPending(t *testing.T) {
	c := loadWith(t, "", `{"LOG_LEVEL":"debug"}`)
	must(t, c.Settings.Save(map[string]string{"DB_MAX_CONNS": "20"}))
	b, err := os.ReadFile(c.Settings.path)
	must(t, err)
	if string(b) == "" || !contains2(string(b), `"LOG_LEVEL": "debug"`) || !contains2(string(b), `"DB_MAX_CONNS": "20"`) {
		t.Fatalf("应保留未改键并写入新键: %s", b)
	}
	if fi, _ := os.Stat(c.Settings.path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("权限应为 0600: %v", fi.Mode())
	}
	v := find(t, c.Settings, "DB_MAX_CONNS")
	if v.Value != "20" || v.Running != "10" {
		t.Fatalf("已保存值 20、运行值 10: %+v", v)
	}
	// 重新加载后运行值即为新值
	c2, err := Load()
	must(t, err)
	if v := find(t, c2.Settings, "DB_MAX_CONNS"); v.Running != "20" {
		t.Fatalf("重启后运行值应为 20: %+v", v)
	}
}

func TestSaveUnwritableKeepsState(t *testing.T) {
	c := loadWith(t, "", "")
	// 把覆盖文件路径换成不存在的目录下的路径，且父级是文件 => MkdirAll 失败
	blocker := filepath.Join(t.TempDir(), "f")
	must(t, os.WriteFile(blocker, []byte("x"), 0o600))
	c.Settings.path = filepath.Join(blocker, "sub", "settings.json")
	if err := c.Settings.Save(map[string]string{"DB_MAX_CONNS": "20"}); err == nil {
		t.Fatal("不可写应返回错误")
	}
	if v := find(t, c.Settings, "DB_MAX_CONNS"); v.Value != "10" {
		t.Fatalf("失败后内存值不应变化: %+v", v)
	}
}

func TestSaveConcurrentNoLostUpdate(t *testing.T) {
	c := loadWith(t, "", "")
	keys := []string{"DB_MAX_CONNS", "LOG_QUEUE_SIZE", "LOG_RETENTION_DAYS", "SESSION_TTL_HOURS"}
	var wg sync.WaitGroup
	for _, k := range keys {
		wg.Add(1)
		go func() { defer wg.Done(); _ = c.Settings.Save(map[string]string{k: "7"}) }()
	}
	wg.Wait()
	for _, k := range keys {
		if v := find(t, c.Settings, k); v.Value != "7" {
			t.Fatalf("%s 更新丢失: %+v", k, v)
		}
	}
}

func TestValidate(t *testing.T) {
	c := loadWith(t, "", "")
	ok := map[string]string{
		"LOG_LEVEL": "warn", "LOG_RETENTION_DAYS": "7", "SESSION_TTL_HOURS": "1", "MAX_REQUEST_BODY_BYTES": "1024",
		"LOG_QUEUE_SIZE": "1", "DB_MAX_CONNS": "5", "HTTP_ADDR": ":9090", "SWAGGER_ENABLED": "false",
		"DATABASE_URL": "postgres://u:p@h:5432/d", "SESSION_SECRET": "0123456789abcdef",
	}
	bad := map[string]string{
		"LOG_LEVEL": "trace", "LOG_RETENTION_DAYS": "0", "SESSION_TTL_HOURS": "-1", "MAX_REQUEST_BODY_BYTES": "x",
		"LOG_QUEUE_SIZE": "0", "DB_MAX_CONNS": "", "HTTP_ADDR": "40001", "SWAGGER_ENABLED": "maybe",
		"DATABASE_URL": "mysql://u:p@h/d", "SESSION_SECRET": "short",
	}
	for k, v := range ok {
		if err := c.Settings.Validate(k, v); err != nil {
			t.Errorf("%s=%q 应合法: %v", k, v, err)
		}
	}
	for k, v := range bad {
		if err := c.Settings.Validate(k, v); err == nil {
			t.Errorf("%s=%q 应非法", k, v)
		}
	}
	if c.Settings.Validate("HTTP_ADDR", ":70000") == nil {
		t.Error("端口越界应非法")
	}
}

func contains2(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestMarkAppliedClearsPendingRestart(t *testing.T) {
	c := loadWith(t, "", "")
	must(t, c.Settings.Save(map[string]string{"DB_MAX_CONNS": "20"}))
	if v := find(t, c.Settings, "DB_MAX_CONNS"); v.Running == v.Value {
		t.Fatalf("保存后未标记时应为待重启: %+v", v)
	}
	c.Settings.MarkApplied("DB_MAX_CONNS")
	if v := find(t, c.Settings, "DB_MAX_CONNS"); v.Running != "20" || v.Value != "20" {
		t.Fatalf("标记后运行值应等于有效值: %+v", v)
	}
}

func TestLookupUnregisteredKeyFromProcessEnv(t *testing.T) {
	c := loadWith(t, "WEB_DIST_DIR=/from/dotenv\n", "")
	t.Setenv("WEB_DIST_DIR", "/from/env")
	if got := c.Settings.Lookup("WEB_DIST_DIR"); got != "/from/env" {
		t.Fatalf("非登记键应读取进程环境变量: %s", got)
	}
}

func TestMetricSettingsValidationAndDefaults(t *testing.T) {
	c := loadWith(t, "", "")
	for _, key := range []string{"METRICS_ALERT_CPU_PCT", "METRICS_ALERT_MEM_PCT", "METRICS_ALERT_DB_POOL_PCT", "METRICS_ALERT_LOG_QUEUE_PCT", "METRICS_ALERT_HTTP_5XX_PCT", "METRICS_ABNORMAL_ERR_PCT"} {
		for _, bad := range []string{"0", "150", "-1", "abc", ""} {
			if err := c.Settings.Validate(key, bad); err == nil {
				t.Errorf("%s=%q 应被拒绝", key, bad)
			}
		}
		if err := c.Settings.Validate(key, "70"); err != nil {
			t.Errorf("%s=70 应合法: %v", key, err)
		}
	}
	for _, key := range []string{"METRICS_ALERT_GC_PAUSE_MS", "METRICS_ALERT_GOROUTINE_GROWTH_PCT", "METRICS_ABNORMAL_MIN_CALLS"} {
		if c.Settings.Validate(key, "0") == nil || c.Settings.Validate(key, "200") != nil {
			t.Errorf("%s 校验不符", key)
		}
	}
	v := find(t, c.Settings, "METRICS_ALERT_CPU_PCT")
	if v.Value != "85" || v.Group != "监控诊断" || v.Mode != port.SettingHot {
		t.Fatalf("默认值/分组/生效方式不符: %+v", v)
	}
	if c.Settings.Effective("METRICS_ALERT_MEM_PCT") != "85" {
		t.Fatal("Effective 应返回默认值")
	}
}

func TestAuditRetentionDays_DefaultAndValidation(t *testing.T) {
	c := loadWith(t, "", "")
	if v := find(t, c.Settings, "AUDIT_RETENTION_DAYS"); v.Value != "365" || v.Mode != port.SettingHot {
		t.Fatalf("默认应为 365 且即时生效: %+v", v)
	}
	if c.AuditRetentionDays != 365 {
		t.Fatalf("Config.AuditRetentionDays=%d", c.AuditRetentionDays)
	}
	for _, ok := range []string{"0", "1", "365"} {
		if err := c.Settings.Validate("AUDIT_RETENTION_DAYS", ok); err != nil {
			t.Errorf("%s 应合法（0 表示永久保留）: %v", ok, err)
		}
	}
	for _, bad := range []string{"-1", "abc", "1.5", ""} {
		if err := c.Settings.Validate("AUDIT_RETENTION_DAYS", bad); err == nil {
			t.Errorf("%q 应被拒绝", bad)
		}
	}
}
