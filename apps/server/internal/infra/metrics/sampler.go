package metrics

import (
	"context"
	"runtime"
	"sync"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

// historySize 采样历史长度：64 次 × 5s ≈ 5 分钟，供诊断做趋势判断。
const historySize = 64

// Sample 一次完整采样，诊断规则的输入。
type Sample struct {
	At      time.Time
	Host    domain.HostSnapshot
	Runtime domain.RuntimeSnapshot
	HTTP    domain.HTTPSnapshot
	DB      domain.DBPoolSnapshot
	Queue   domain.LogQueueSnapshot

	CallInflight int64
	CallP95MS    *int64
	// 相对上一次采样的增量
	DBWaitDelta  int64
	DroppedDelta int64
}

// SamplerConfig 采样器依赖；Pool/Queue 为空表示该项不可用。
type SamplerConfig struct {
	Source     Source
	CgroupRoot string
	HTTP       *HTTPCollector
	Calls      *Collector
	Pool       func() domain.DBPoolSnapshot
	Queue      func() domain.LogQueueSnapshot
	Thresholds func() domain.MetricThresholds
	Interval   time.Duration
	Now        func() time.Time
}

// Sampler 后台定时采样主机/运行时/连接池/队列指标，并驱动瓶颈诊断。请求路径只读缓存，不触发采样。
type Sampler struct {
	cfg    SamplerConfig
	cg     *cgroupReader
	engine *Engine
	start  time.Time

	mu      sync.RWMutex
	history []Sample
	alerts  []domain.Alert

	// 仅采样 goroutine 访问
	prevNet    [2]uint64
	prevNetAt  time.Time
	hasPrevNet bool
	prevNumGC  uint32
}

var _ port.SystemMetricsReader = (*Sampler)(nil)

func NewSampler(cfg SamplerConfig) *Sampler {
	if cfg.Interval <= 0 {
		cfg.Interval = 5 * time.Second
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Thresholds == nil {
		cfg.Thresholds = DefaultThresholds
	}
	return &Sampler{cfg: cfg, cg: newCgroupReader(cfg.CgroupRoot), engine: NewEngine(), start: cfg.Now()}
}

// Run 阻塞运行直到 ctx 结束；启动时立即采样一次。
func (s *Sampler) Run(ctx context.Context) {
	s.SampleOnce()
	t := time.NewTicker(s.cfg.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.SampleOnce()
		}
	}
}

// SampleOnce 采样一次并更新诊断结果。任何单项失败只会使对应字段不可用。
func (s *Sampler) SampleOnce() {
	defer func() { _ = recover() }()
	now := s.cfg.Now()
	sm := Sample{At: now}
	sm.Host = s.readHost(now)
	sm.Runtime = s.readRuntime(now)
	if s.cfg.HTTP != nil {
		sm.HTTP = s.cfg.HTTP.Snapshot()
	}
	if s.cfg.Pool != nil {
		sm.DB = s.cfg.Pool()
	}
	if s.cfg.Queue != nil {
		sm.Queue = s.cfg.Queue()
	}
	if s.cfg.Calls != nil {
		g := s.cfg.Calls.Global()
		sm.CallInflight, sm.CallP95MS = g.Inflight, g.P95MS
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if n := len(s.history); n > 0 {
		prev := s.history[n-1]
		sm.DBWaitDelta = max(0, sm.DB.WaitCount-prev.DB.WaitCount)
		sm.DroppedDelta = max(0, (sm.Queue.Dropped+sm.Queue.Failed)-(prev.Queue.Dropped+prev.Queue.Failed))
	}
	s.history = append(s.history, sm)
	if len(s.history) > historySize {
		s.history = s.history[len(s.history)-historySize:]
	}
	s.alerts = s.engine.Evaluate(s.history, s.cfg.Thresholds())
}

func (s *Sampler) readHost(now time.Time) domain.HostSnapshot {
	var h domain.HostSnapshot
	src := s.cfg.Source
	if src == nil {
		return h
	}
	// CPU：容器有 CPU 限额时以限额为分母，否则取宿主机整体
	if pct, ok := s.cg.cpuPercent(now); ok {
		h.CPUPercent, h.CPUBasis = &pct, "container"
	} else if _, limited := s.cg.cpuLimitCores(); limited {
		// 有限额但尚未建立基线：本次不报 CPU，避免错用宿主机口径
	} else if v, err := src.CPUPercent(); err == nil {
		h.CPUPercent, h.CPUBasis = &v, "host"
	}
	if a, b, c, err := src.LoadAvg(); err == nil {
		h.Load1, h.Load5, h.Load15 = &a, &b, &c
	}
	if used, limit, ok := s.cg.memory(); ok {
		pct := float64(used) * 100 / float64(limit)
		h.MemUsedBytes, h.MemTotalBytes, h.MemPercent, h.MemBasis = &used, &limit, &pct, "container"
	} else if used, total, err := src.Memory(); err == nil && total > 0 {
		pct := float64(used) * 100 / float64(total)
		h.MemUsedBytes, h.MemTotalBytes, h.MemPercent, h.MemBasis = &used, &total, &pct, "host"
	}
	if used, total, err := src.Swap(); err == nil {
		h.SwapUsedBytes, h.SwapTotalBytes = &used, &total
	}
	if v, err := src.DiskPercent(); err == nil {
		h.DiskPercent = &v
	}
	if rx, tx, err := src.NetBytes(); err == nil {
		if s.hasPrevNet {
			if dt := now.Sub(s.prevNetAt).Seconds(); dt > 0 && rx >= s.prevNet[0] && tx >= s.prevNet[1] {
				a, b := float64(rx-s.prevNet[0])/dt, float64(tx-s.prevNet[1])/dt
				h.NetRxBPS, h.NetTxBPS = &a, &b
			}
		}
		s.prevNet, s.prevNetAt, s.hasPrevNet = [2]uint64{rx, tx}, now, true
	}
	return h
}

func (s *Sampler) readRuntime(now time.Time) domain.RuntimeSnapshot {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	r := domain.RuntimeSnapshot{
		Goroutines: runtime.NumGoroutine(), HeapAllocB: ms.HeapAlloc, HeapInuseB: ms.HeapInuse,
		GCCount: ms.NumGC, UptimeSeconds: int64(now.Sub(s.start).Seconds()),
	}
	// 上一采样间隔内新发生的 GC 的最大暂停（PauseNs 为 256 项环形缓冲）
	from := s.prevNumGC
	if ms.NumGC-from > 256 {
		from = ms.NumGC - 256
	}
	var maxNs uint64
	for n := from + 1; n <= ms.NumGC; n++ {
		if p := ms.PauseNs[(n+255)%256]; p > maxNs {
			maxNs = p
		}
	}
	s.prevNumGC = ms.NumGC
	r.GCPauseMaxMS = float64(maxNs) / 1e6
	if s.cfg.Source != nil {
		if n, err := s.cfg.Source.NumFDs(); err == nil {
			r.FDs = &n
		}
	}
	return r
}

// System 返回最近一次采样与诊断结果；尚无采样时返回零值（SampledAtMS=0）。
func (s *Sampler) System() domain.SystemSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.history) == 0 {
		return domain.SystemSnapshot{}
	}
	last := s.history[len(s.history)-1]
	alerts := make([]domain.Alert, len(s.alerts))
	copy(alerts, s.alerts)
	return domain.SystemSnapshot{
		SampledAtMS: last.At.UnixMilli(), Host: last.Host, Runtime: last.Runtime,
		HTTP: last.HTTP, DB: last.DB, LogQueue: last.Queue, Alerts: alerts,
	}
}
