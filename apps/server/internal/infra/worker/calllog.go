package worker

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

const (
	batchSize     = 200
	flushInterval = time.Second
)

// CallLogWorker 请求 goroutine 只非阻塞投递到有界 channel，后台 goroutine 批量入库。
// 队列满时丢弃并计数；进程异常退出时队列内未落库的日志会丢失（已知取舍）。
type CallLogWorker struct {
	repo       port.CallLogRepository
	partitions port.PartitionManager
	ch         chan *domain.CallEvent
	dropped    atomic.Int64
	failed     atomic.Int64
	written    atomic.Int64
}

func NewCallLogWorker(repo port.CallLogRepository, partitions port.PartitionManager, queueSize int) *CallLogWorker {
	return &CallLogWorker{repo: repo, partitions: partitions, ch: make(chan *domain.CallEvent, queueSize)}
}

// Record 实现 port.CallRecorder；使用 select-default，永不阻塞请求。
func (w *CallLogWorker) Record(ev *domain.CallEvent) {
	select {
	case w.ch <- ev:
	default:
		w.dropped.Add(1)
	}
}

// Stats 返回已写入 / 因队列满丢弃 / 因写库失败丢弃的事件数。
func (w *CallLogWorker) Stats() (written, dropped, failed int64) {
	return w.written.Load(), w.dropped.Load(), w.failed.Load()
}

// QueueLen / QueueCap 返回队列当前深度与容量。
func (w *CallLogWorker) QueueLen() int { return len(w.ch) }
func (w *CallLogWorker) QueueCap() int { return cap(w.ch) }

// Run 阻塞运行；ctx 结束后把队列内剩余事件尽力写入（最长 10s）再返回。
func (w *CallLogWorker) Run(ctx context.Context) {
	tick := time.NewTicker(flushInterval)
	defer tick.Stop()
	buf := make([]*domain.CallEvent, 0, batchSize)
	var lastDropped int64

	flush := func(c context.Context) {
		if len(buf) > 0 {
			w.write(c, buf)
			buf = buf[:0]
		}
	}
	for {
		select {
		case ev := <-w.ch:
			buf = append(buf, ev)
			if len(buf) >= batchSize {
				flush(ctx)
			}
		case <-tick.C:
			flush(ctx)
			if d := w.dropped.Load(); d != lastDropped {
				slog.Warn("调用日志队列已满，事件被丢弃", "dropped_total", d)
				lastDropped = d
			}
		case <-ctx.Done():
			final, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			for {
				select {
				case ev := <-w.ch:
					buf = append(buf, ev)
					if len(buf) >= batchSize {
						flush(final)
					}
				default:
					flush(final)
					return
				}
			}
		}
	}
}

// write 写库；缺分区时先建分区再重试一次（自愈）。其余失败记录并丢弃该批。
func (w *CallLogWorker) write(ctx context.Context, batch []*domain.CallEvent) {
	err := w.repo.WriteBatch(ctx, batch)
	if errors.Is(err, port.ErrNoPartition) {
		from, to := batch[0].CreatedAt, batch[0].CreatedAt
		for _, e := range batch {
			if e.CreatedAt.Before(from) {
				from = e.CreatedAt
			}
			if e.CreatedAt.After(to) {
				to = e.CreatedAt
			}
		}
		if perr := w.partitions.EnsureRange(ctx, from, to); perr != nil {
			slog.Error("补建日志分区失败", "err", perr)
		} else {
			err = w.repo.WriteBatch(ctx, batch)
		}
	}
	if err != nil {
		w.failed.Add(int64(len(batch)))
		slog.Error("调用日志批量写入失败", "count", len(batch), "err", err)
		return
	}
	w.written.Add(int64(len(batch)))
}
