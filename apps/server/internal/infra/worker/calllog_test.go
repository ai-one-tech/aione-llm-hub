package worker

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

type fakeRepo struct {
	mu      sync.Mutex
	batches [][]*domain.CallEvent
	failOne bool
}

func (f *fakeRepo) WriteBatch(_ context.Context, ev []*domain.CallEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failOne {
		f.failOne = false
		return port.ErrNoPartition
	}
	f.batches = append(f.batches, append([]*domain.CallEvent(nil), ev...))
	return nil
}
func (f *fakeRepo) Search(context.Context, port.CallLogFilter) ([]domain.CallLogItem, int64, error) {
	return nil, 0, nil
}
func (f *fakeRepo) Get(context.Context, int64, int64) (*domain.CallLogDetail, error) {
	return nil, errors.New("unused")
}
func (f *fakeRepo) total() (n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, b := range f.batches {
		n += len(b)
	}
	return
}

type fakePM struct{ ensured int }

func (p *fakePM) EnsureRange(context.Context, time.Time, time.Time) error { p.ensured++; return nil }
func (p *fakePM) DropExpired(context.Context, time.Time, int) ([]string, error) {
	return nil, nil
}

func TestRecordNeverBlocksWhenFull(t *testing.T) {
	w := NewCallLogWorker(&fakeRepo{}, &fakePM{}, 2)
	done := make(chan struct{})
	go func() {
		for i := 0; i < 10; i++ {
			w.Record(&domain.CallEvent{})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Record 不应阻塞")
	}
	if _, dropped, _ := w.Stats(); dropped != 8 {
		t.Fatalf("dropped=%d", dropped)
	}
}

func TestShutdownFlushesQueue(t *testing.T) {
	repo := &fakeRepo{}
	w := NewCallLogWorker(repo, &fakePM{}, 100)
	for i := 0; i < 5; i++ {
		w.Record(&domain.CallEvent{CreatedAt: time.Now()})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w.Run(ctx)
	if repo.total() != 5 {
		t.Fatalf("停机应刷出队列，实际 %d", repo.total())
	}
}

func TestMissingPartitionSelfHeals(t *testing.T) {
	repo, pm := &fakeRepo{failOne: true}, &fakePM{}
	w := NewCallLogWorker(repo, pm, 10)
	w.Record(&domain.CallEvent{CreatedAt: time.Now()})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w.Run(ctx)
	if pm.ensured != 1 || repo.total() != 1 {
		t.Fatalf("ensured=%d total=%d", pm.ensured, repo.total())
	}
}

func TestQueueLenAndCap(t *testing.T) {
	w := NewCallLogWorker(&fakeRepo{}, nil, 4)
	if w.QueueCap() != 4 || w.QueueLen() != 0 {
		t.Fatalf("初始: len=%d cap=%d", w.QueueLen(), w.QueueCap())
	}
	w.Record(&domain.CallEvent{})
	w.Record(&domain.CallEvent{})
	if w.QueueLen() != 2 {
		t.Fatalf("入队后长度应为 2: %d", w.QueueLen())
	}
}
