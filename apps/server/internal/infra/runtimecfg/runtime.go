// Package runtimecfg 持有可在运行期热更新的参数（并发安全）。
package runtimecfg

import (
	"strconv"
	"sync/atomic"
	"time"

	"aione-llm-hub/server/internal/infra/config"
	"aione-llm-hub/server/internal/infra/logger"
)

// Runtime 即时生效参数的当前值。
type Runtime struct {
	sessionTTL    atomic.Int64 // time.Duration
	maxBodyBytes  atomic.Int64
	retentionDays atomic.Int64
	globalDebug   atomic.Bool
}

func New(c *config.Config) *Runtime {
	r := &Runtime{}
	r.sessionTTL.Store(int64(time.Duration(c.SessionTTLHours) * time.Hour))
	r.maxBodyBytes.Store(c.MaxRequestBodyBytes)
	r.retentionDays.Store(int64(c.LogRetentionDays))
	r.globalDebug.Store(c.GlobalDebug)
	return r
}

func (r *Runtime) SessionTTL() time.Duration { return time.Duration(r.sessionTTL.Load()) }
func (r *Runtime) MaxBodyBytes() int64       { return r.maxBodyBytes.Load() }
func (r *Runtime) RetentionDays() int        { return int(r.retentionDays.Load()) }
func (r *Runtime) GlobalDebug() bool         { return r.globalDebug.Load() }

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
	case "LOG_RETENTION_DAYS":
		if n, err := strconv.ParseInt(value, 10, 32); err == nil {
			r.retentionDays.Store(n)
		}
	}
}
