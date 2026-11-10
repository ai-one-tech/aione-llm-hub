package metrics

import (
	"errors"
	"testing"
	"time"

	"aione-llm-hub/server/internal/domain"
)

type fakeSource struct {
	calls                             int
	cpu                               float64
	loadErr, memErr, swapErr, diskErr error
	netRx, netTx                      uint64
	netErr, fdErr                     error
}

func (f *fakeSource) CPUPercent() (float64, error) { f.calls++; return f.cpu, nil }
func (f *fakeSource) LoadAvg() (float64, float64, float64, error) {
	f.calls++
	return 1, 2, 3, f.loadErr
}
func (f *fakeSource) Memory() (uint64, uint64, error) { f.calls++; return 50, 100, f.memErr }
func (f *fakeSource) Swap() (uint64, uint64, error)   { f.calls++; return 1, 10, f.swapErr }
func (f *fakeSource) DiskPercent() (float64, error)   { f.calls++; return 42, f.diskErr }
func (f *fakeSource) NetBytes() (uint64, uint64, error) {
	f.calls++
	return f.netRx, f.netTx, f.netErr
}
func (f *fakeSource) NumFDs() (int, error) { f.calls++; return 12, f.fdErr }

func newTestSampler(src Source, cgroupRoot string, ck *clock) *Sampler {
	return NewSampler(SamplerConfig{Source: src, CgroupRoot: cgroupRoot, Now: ck.now})
}

func TestSamplerHostFieldsUnavailableDoNotAffectOthers(t *testing.T) {
	src := &fakeSource{cpu: 33, loadErr: errors.New("unsupported"), fdErr: errors.New("x")}
	ck := &clock{t: time.Now()}
	s := newTestSampler(src, t.TempDir(), ck)
	s.SampleOnce()
	h := s.System().Host
	if h.Load1 != nil {
		t.Fatal("load 不可用应为 nil")
	}
	if h.CPUPercent == nil || *h.CPUPercent != 33 || h.CPUBasis != "host" {
		t.Fatalf("CPU 应取宿主机口径: %+v", h)
	}
	if h.MemPercent == nil || *h.MemPercent != 50 || h.MemBasis != "host" || h.DiskPercent == nil || *h.DiskPercent != 42 {
		t.Fatalf("其余指标应正常: %+v", h)
	}
	if s.System().Runtime.FDs != nil || s.System().Runtime.Goroutines == 0 {
		t.Fatalf("FD 不可用应为 nil，其余运行时指标正常: %+v", s.System().Runtime)
	}
}

func TestSamplerReadsCacheNotSource(t *testing.T) {
	src := &fakeSource{}
	s := newTestSampler(src, t.TempDir(), &clock{t: time.Now()})
	s.SampleOnce()
	n := src.calls
	for i := 0; i < 10; i++ {
		_ = s.System()
	}
	if src.calls != n {
		t.Fatalf("读取不应触发采样: %d -> %d", n, src.calls)
	}
}

func TestSamplerContainerBasis(t *testing.T) {
	root := t.TempDir()
	write(t, root, "cgroup.controllers", "cpu memory")
	write(t, root, "memory.max", "1000\n")
	write(t, root, "memory.current", "750\n")
	ck := &clock{t: time.Now()}
	s := newTestSampler(&fakeSource{}, root, ck)
	s.SampleOnce()
	h := s.System().Host
	if h.MemBasis != "container" || h.MemPercent == nil || *h.MemPercent != 75 {
		t.Fatalf("应以容器限额为口径: %+v", h)
	}
}

func TestSamplerNetRateAndDeltas(t *testing.T) {
	src := &fakeSource{}
	ck := &clock{t: time.Now()}
	waits, dropped := int64(0), int64(0)
	s := NewSampler(SamplerConfig{Source: src, CgroupRoot: t.TempDir(), Now: ck.now,
		Pool:  func() domain.DBPoolSnapshot { return domain.DBPoolSnapshot{Max: 10, WaitCount: waits} },
		Queue: func() domain.LogQueueSnapshot { return domain.LogQueueSnapshot{Cap: 100, Dropped: dropped} }})
	s.SampleOnce()
	if s.System().Host.NetRxBPS != nil {
		t.Fatal("首次采样无速率")
	}
	ck.add(5 * time.Second)
	src.netRx, src.netTx = 5000, 1000
	waits, dropped = 3, 2
	s.SampleOnce()
	h := s.System().Host
	if h.NetRxBPS == nil || *h.NetRxBPS != 1000 || *h.NetTxBPS != 200 {
		t.Fatalf("网络速率应为差分/间隔: %+v", h)
	}
	last := s.history[len(s.history)-1]
	if last.DBWaitDelta != 3 || last.DroppedDelta != 2 {
		t.Fatalf("增量计算错误: %+v", last)
	}
	ck.add(5 * time.Second)
	s.SampleOnce()
	if last := s.history[len(s.history)-1]; last.DBWaitDelta != 0 || last.DroppedDelta != 0 {
		t.Fatalf("无新增时增量应为 0: %+v", last)
	}
}

func TestSamplerHistoryBounded(t *testing.T) {
	ck := &clock{t: time.Now()}
	s := newTestSampler(&fakeSource{}, t.TempDir(), ck)
	for i := 0; i < historySize+10; i++ {
		ck.add(5 * time.Second)
		s.SampleOnce()
	}
	if len(s.history) != historySize {
		t.Fatalf("历史应受限: %d", len(s.history))
	}
}

func TestSystemBeforeFirstSample(t *testing.T) {
	s := newTestSampler(&fakeSource{}, t.TempDir(), &clock{t: time.Now()})
	if s.System().SampledAtMS != 0 {
		t.Fatal("尚无采样应返回零值")
	}
}

func TestGopsutilSourceSmoke(t *testing.T) {
	src := NewGopsutilSource()
	if _, total, err := src.Memory(); err != nil || total == 0 {
		t.Skipf("当前平台无法读取内存: %v", err)
	}
	if _, err := src.DiskPercent(); err != nil {
		t.Logf("磁盘不可用: %v", err)
	}
}
