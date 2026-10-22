package worker

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"os"
	"sync"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

// TaskRunner 执行一个已被抢占的评测任务。
type TaskRunner interface {
	Run(ctx context.Context, task domain.EvalTask, instance string) error
}

// EvalScheduler 评测调度器：周期性抢占「运行中且租约空闲/过期」的任务并执行。
// 租约基于数据库心跳，进程崩溃后心跳过期（StaleAfter）即可被本实例或其他实例接管续跑。
type EvalScheduler struct {
	leases port.EvalLeaseRepository
	runner TaskRunner

	Instance   string
	MaxTasks   int           // 单实例同时执行的任务数
	Interval   time.Duration // 抢占轮询间隔
	StaleAfter time.Duration // 心跳超过该时长视为租约过期

	mu      sync.Mutex
	running int
	wg      sync.WaitGroup
}

func NewEvalScheduler(leases port.EvalLeaseRepository, runner TaskRunner) *EvalScheduler {
	return &EvalScheduler{
		leases: leases, runner: runner, Instance: newInstanceID(), MaxTasks: 2,
		Interval: 5 * time.Second, StaleAfter: 30 * time.Second,
	}
}

func newInstanceID() string {
	host, _ := os.Hostname()
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return host + "-" + hex.EncodeToString(b)
}

func (s *EvalScheduler) free() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.MaxTasks - s.running
}

// RunOnce 抢占并启动任务（异步执行）。
func (s *EvalScheduler) RunOnce(ctx context.Context) error {
	n := s.free()
	if n <= 0 {
		return nil
	}
	tasks, err := s.leases.Claim(ctx, s.Instance, int(s.StaleAfter.Seconds()), n)
	if err != nil {
		return err
	}
	for _, t := range tasks {
		s.mu.Lock()
		s.running++
		s.mu.Unlock()
		s.wg.Add(1)
		go func(t domain.EvalTask) {
			defer s.wg.Done()
			defer func() { s.mu.Lock(); s.running--; s.mu.Unlock() }()
			slog.Info("评测任务开始执行", "task", t.ID, "instance", s.Instance)
			if err := s.runner.Run(ctx, t, s.Instance); err != nil {
				slog.Error("评测任务执行异常", "task", t.ID, "err", err)
			}
		}(t)
	}
	return nil
}

// Run 周期调度直到 ctx 结束，并等待在途任务退出（未完成任务保持 running，心跳过期后由实例接管）。
func (s *EvalScheduler) Run(ctx context.Context) {
	t := time.NewTicker(s.Interval)
	defer t.Stop()
	for {
		if err := s.RunOnce(ctx); err != nil && ctx.Err() == nil {
			slog.Error("评测调度失败", "err", err)
		}
		select {
		case <-t.C:
		case <-ctx.Done():
			s.wg.Wait()
			return
		}
	}
}
