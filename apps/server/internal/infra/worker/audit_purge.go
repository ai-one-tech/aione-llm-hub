package worker

import (
	"context"
	"log/slog"
	"time"
)

// AuditPurgeJob 每日清理超过保留期限的审计日志；保留天数每轮读取，支持运行期调整，0 表示永久保留。
type AuditPurgeJob struct {
	purge    func(ctx context.Context, now time.Time, days int) (int64, error)
	days     func() int
	interval time.Duration
	now      func() time.Time
}

func NewAuditPurgeJob(purge func(ctx context.Context, now time.Time, days int) (int64, error), days func() int) *AuditPurgeJob {
	return &AuditPurgeJob{purge: purge, days: days, interval: 24 * time.Hour, now: time.Now}
}

// RunOnce 执行一轮清理，失败只记日志。
func (j *AuditPurgeJob) RunOnce(ctx context.Context) {
	days := j.days()
	n, err := j.purge(ctx, j.now(), days)
	if err != nil {
		slog.Error("审计日志清理失败", "err", err)
		return
	}
	if n > 0 {
		slog.Info("已清理过期审计日志", "deleted", n, "retention_days", days)
	}
}

// Run 启动时先执行一轮，之后每日一轮，直到 ctx 结束。
func (j *AuditPurgeJob) Run(ctx context.Context) {
	j.RunOnce(ctx)
	t := time.NewTicker(j.interval)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			j.RunOnce(ctx)
		case <-ctx.Done():
			return
		}
	}
}
