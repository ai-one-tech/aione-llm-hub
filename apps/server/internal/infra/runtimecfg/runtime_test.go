package runtimecfg

import (
	"testing"
	"time"

	"aione-llm-hub/server/internal/infra/config"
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
