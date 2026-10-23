package worker

import (
	"context"
	"log/slog"
	"time"

	"aione-llm-hub/server/internal/usecase/port"
)

const futurePartitionDays = 3

// PartitionJob 维护调用日志分区：提前创建未来分区，物理删除超过保留期的分区。
type PartitionJob struct {
	pm            port.PartitionManager
	retentionDays func() int // 每次执行时读取，支持运行期调整
	interval      time.Duration
	now           func() time.Time
}

func NewPartitionJob(pm port.PartitionManager, retentionDays func() int) *PartitionJob {
	return &PartitionJob{pm: pm, retentionDays: retentionDays, interval: time.Hour, now: time.Now}
}

// RunOnce 创建 [今天, 今天+N] 的分区并清理过期分区。
func (j *PartitionJob) RunOnce(ctx context.Context) error {
	now := j.now()
	if err := j.pm.EnsureRange(ctx, now, now.AddDate(0, 0, futurePartitionDays)); err != nil {
		return err
	}
	dropped, err := j.pm.DropExpired(ctx, now, j.retentionDays())
	if len(dropped) > 0 {
		slog.Info("已删除过期日志分区", "partitions", dropped, "retention_days", j.retentionDays())
	}
	return err
}

// Run 周期执行直到 ctx 结束；启动时的首次执行由 main 同步完成。
func (j *PartitionJob) Run(ctx context.Context) {
	t := time.NewTicker(j.interval)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			if err := j.RunOnce(ctx); err != nil {
				slog.Error("日志分区维护失败", "err", err)
			}
		case <-ctx.Done():
			return
		}
	}
}
