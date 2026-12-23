package runtimecfg

import (
	"testing"
	"time"

	"aione-llm-hub/server/internal/infra/config"
	"aione-llm-hub/server/internal/infra/metrics"
)

func TestApplyHot(t *testing.T) {
	r := New(&config.Config{SessionTTLHours: 12, MaxRequestBodyBytes: 1 << 20, LogRetentionDays: 30})
	if r.SessionTTL() != 12*time.Hour || r.MaxBodyBytes() != 1<<20 || r.RetentionDays() != 30 {
		t.Fatal("初始值不符")
	}
	r.Apply("SESSION_TTL_HOURS", "1")
	r.Apply("MAX_REQUEST_BODY_BYTES", "1024")
	r.Apply("LOG_RETENTION_DAYS", "7")
	r.Apply("DB_MAX_CONNS", "99") // 非即时参数应被忽略
	if r.SessionTTL() != time.Hour || r.MaxBodyBytes() != 1024 || r.RetentionDays() != 7 {
		t.Fatal("热更新后的值不符")
	}
}

func loadConfig(t *testing.T) *config.Config {
	t.Helper()
	t.Setenv("APP_ENV", "local-dev")
	t.Setenv("ENV_DIR", t.TempDir())
	t.Setenv("DATABASE_URL", "postgres://u:p@127.0.0.1/db")
	t.Setenv("SESSION_SECRET", "0123456789abcdef")
	c, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestMetricThresholdDefaultsMatchMetricsPackage(t *testing.T) {
	r := New(loadConfig(t))
	if got, want := r.Thresholds(), metrics.DefaultThresholds(); got != want {
		t.Fatalf("设置默认值与 metrics 默认阈值不一致: %+v != %+v", got, want)
	}
}

func TestMetricThresholdApplyHot(t *testing.T) {
	r := New(loadConfig(t))
	r.Apply("METRICS_ALERT_CPU_PCT", "70")
	r.Apply("METRICS_ABNORMAL_MIN_CALLS", "20")
	r.Apply("METRICS_ALERT_MEM_PCT", "abc") // 非法值被忽略
	th := r.Thresholds()
	if th.CPUPct != 70 || th.AbnormalMinCalls != 20 || th.MemPct != 85 {
		t.Fatalf("热更新后的阈值不符: %+v", th)
	}
}

func TestApplyAuditRetentionDays(t *testing.T) {
	r := New(&config.Config{AuditRetentionDays: 365})
	if r.AuditRetentionDays() != 365 {
		t.Fatal("初始值不符")
	}
	r.Apply("AUDIT_RETENTION_DAYS", "0")
	if r.AuditRetentionDays() != 0 {
		t.Fatal("0（永久保留）应可热更新")
	}
	r.Apply("AUDIT_RETENTION_DAYS", "30")
	if r.AuditRetentionDays() != 30 {
		t.Fatal("热更新后的值不符")
	}
}
