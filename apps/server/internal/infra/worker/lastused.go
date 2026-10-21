// Package worker 后台任务：last_used 回写、日志批量写入、分区维护等。
package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"aione-llm-hub/server/internal/usecase/port"
)

// LastUsedTracker 收集 API Key 的最近使用，定时批量回写；Touch 不触碰数据库，不阻塞热路径。
type LastUsedTracker struct {
	repo     port.ApiKeyRepository
	interval time.Duration
	mu       sync.Mutex
	pending  map[int64]time.Time
}

func NewLastUsedTracker(repo port.ApiKeyRepository, interval time.Duration) *LastUsedTracker {
	return &LastUsedTracker{repo: repo, interval: interval, pending: map[int64]time.Time{}}
}

func (t *LastUsedTracker) Touch(id int64) {
	t.mu.Lock()
	t.pending[id] = time.Now()
	t.mu.Unlock()
}

func (t *LastUsedTracker) flush(ctx context.Context) {
	t.mu.Lock()
	batch := t.pending
	t.pending = map[int64]time.Time{}
	t.mu.Unlock()
	if len(batch) == 0 {
		return
	}
	ids := make([]int64, 0, len(batch))
	var latest time.Time
	for id, at := range batch {
		ids = append(ids, id)
		if at.After(latest) {
			latest = at
		}
	}
	if err := t.repo.TouchLastUsed(ctx, ids, latest); err != nil {
		slog.Error("回写 api_key.last_used_at 失败", "err", err)
	}
}

// Run 阻塞运行直到 ctx 结束，退出前做最后一次回写。
func (t *LastUsedTracker) Run(ctx context.Context) {
	tick := time.NewTicker(t.interval)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			t.flush(ctx)
		case <-ctx.Done():
			final, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			t.flush(final)
			cancel()
			return
		}
	}
}
