// Package runtimecfg 持有可在运行期热更新的参数（并发安全）。
package runtimecfg

import (
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/config"
	"aione-llm-hub/server/internal/infra/logger"
)

// Runtime 即时生效参数的当前值。
type Runtime struct {
	sessionTTL         atomic.Int64 // time.Duration
	maxBodyBytes       atomic.Int64
	retentionDays      atomic.Int64
	auditRetentionDays atomic.Int64
	globalDebug        atomic.Bool

	thMu sync.RWMutex
	th   domain.MetricThresholds
}

func New(c *config.Config) *Runtime {
	r := &Runtime{}
	r.sessionTTL.Store(int64(time.Duration(c.SessionTTLHours) * time.Hour))
	r.maxBodyBytes.Store(c.MaxRequestBodyBytes)
	r.retentionDays.Store(int64(c.LogRetentionDays))
	r.auditRetentionDays.Store(int64(c.AuditRetentionDays))
	r.globalDebug.Store(c.GlobalDebug)
	for key := range metricKeys {
		if c.Settings != nil {
			r.Apply(key, c.Settings.Effective(key))
		}
	}
	return r
}

// metricKeys 监控诊断阈值设置项到阈值字段的映射。
var metricKeys = map[string]func(*domain.MetricThresholds) *int{
	"METRICS_ALERT_CPU_PCT":              func(t *domain.MetricThresholds) *int { return &t.CPUPct },
	"METRICS_ALERT_MEM_PCT":              func(t *domain.MetricThresholds) *int { return &t.MemPct },
	"METRICS_ALERT_DB_POOL_PCT":          func(t *domain.MetricThresholds) *int { return &t.DBPoolPct },
	"METRICS_ALERT_LOG_QUEUE_PCT":        func(t *domain.MetricThresholds) *int { return &t.LogQueuePct },
	"METRICS_ALERT_GC_PAUSE_MS":          func(t *domain.MetricThresholds) *int { return &t.GCPauseMS },
	"METRICS_ALERT_GOROUTINE_GROWTH_PCT": func(t *domain.MetricThresholds) *int { return &t.GoroutineGrowth },
	"METRICS_ALERT_HTTP_5XX_PCT":         func(t *domain.MetricThresholds) *int { return &t.HTTP5xxPct },
	"METRICS_ABNORMAL_MIN_CALLS":         func(t *domain.MetricThresholds) *int { return &t.AbnormalMinCalls },
	"METRICS_ABNORMAL_ERR_PCT":           func(t *domain.MetricThresholds) *int { return &t.AbnormalErrPct },
}

// Thresholds 返回当前的监控诊断阈值。
func (r *Runtime) Thresholds() domain.MetricThresholds {
	r.thMu.RLock()
	defer r.thMu.RUnlock()
	return r.th
}

func (r *Runtime) SessionTTL() time.Duration { return time.Duration(r.sessionTTL.Load()) }
func (r *Runtime) MaxBodyBytes() int64       { return r.maxBodyBytes.Load() }
func (r *Runtime) RetentionDays() int        { return int(r.retentionDays.Load()) }

// AuditRetentionDays 审计日志保留天数，0 表示永久保留。
func (r *Runtime) AuditRetentionDays() int { return int(r.auditRetentionDays.Load()) }
func (r *Runtime) GlobalDebug() bool       { return r.globalDebug.Load() }

// Apply 应用一个即时生效参数；非即时参数忽略。值已在保存前校验过。
func (r *Runtime) Apply(key, value string) {
	switch key {
	case "LOG_LEVEL":
		logger.SetLevel(value)
	case "SESSION_TTL_HOURS":
		if n, err := strconv.ParseInt(value, 10, 32); err == nil {
			r.sessionTTL.Store(int64(time.Duration(n) * time.Hour))
		}
	case "MAX_REQUEST_BODY_BYTES":
		if n, err := strconv.ParseInt(value, 10, 32); err == nil {
			r.maxBodyBytes.Store(n)
		}
	case "GLOBAL_DEBUG":
		if b, err := strconv.ParseBool(value); err == nil {
			r.globalDebug.Store(b)
		}
	case "AUDIT_RETENTION_DAYS":
		if n, err := strconv.ParseInt(value, 10, 32); err == nil && n >= 0 {
			r.auditRetentionDays.Store(n)
		}
	case "LOG_RETENTION_DAYS":
		if n, err := strconv.ParseInt(value, 10, 32); err == nil {
			r.retentionDays.Store(n)
		}
	default:
		if field, ok := metricKeys[key]; ok {
			if n, err := strconv.ParseInt(value, 10, 32); err == nil && n > 0 {
				r.thMu.Lock()
				*field(&r.th) = int(n)
				r.thMu.Unlock()
			}
		}
	}
}
