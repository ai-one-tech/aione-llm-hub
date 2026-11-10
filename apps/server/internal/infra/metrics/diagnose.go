package metrics

import (
	"time"

	"aione-llm-hub/server/internal/domain"
)

const (
	// 连续多少次采样越线才触发 / 连续多少次采样恢复才清除。
	triggerStreak = 3
	clearStreak   = 3
	// 持续超过该时长的提示升级为严重。
	criticalAfter = 5 * time.Minute

	LevelWarning  = "warning"
	LevelCritical = "critical"
)

// rule 一条诊断规则。eval 返回当前值与是否越线；ok=false 表示无足够数据，按“未越线”处理。
type rule struct {
	id, metric, unit, advice string
	pct                      bool // 值为 0..100 的百分比：越线与 100% 的中点即为严重
	threshold                func(domain.MetricThresholds) float64
	eval                     func(h []Sample, th domain.MetricThresholds) (value float64, over, ok bool)
}

type ruleState struct {
	over, under int
	active      bool
	since       time.Time
	value       float64
}

// Engine 瓶颈诊断规则引擎：纯规则、带去抖，状态仅保存在内存。
type Engine struct {
	rules  []rule
	states map[string]*ruleState
}

func NewEngine() *Engine {
	return &Engine{rules: defaultRules(), states: map[string]*ruleState{}}
}

// Evaluate 用最新一次采样（h 的最后一项，h 按时间升序）更新各规则状态并返回当前提示，按严重级别降序。
func (e *Engine) Evaluate(h []Sample, th domain.MetricThresholds) []domain.Alert {
	if len(h) == 0 {
		return nil
	}
	now := h[len(h)-1].At
	var crit, warn []domain.Alert
	for _, r := range e.rules {
		st := e.states[r.id]
		if st == nil {
			st = &ruleState{}
			e.states[r.id] = st
		}
		value, over, ok := r.eval(h, th)
		if ok {
			st.value = value
		}
		if ok && over {
			st.over, st.under = st.over+1, 0
			if !st.active && st.over >= triggerStreak {
				st.active, st.since = true, now
			}
		} else {
			st.under, st.over = st.under+1, 0
			if st.active && st.under >= clearStreak {
				st.active = false
			}
		}
		if !st.active {
			continue
		}
		thr := r.threshold(th)
		level := LevelWarning
		if now.Sub(st.since) >= criticalAfter || (r.pct && st.value >= (thr+100)/2) {
			level = LevelCritical
		}
		a := domain.Alert{Rule: r.id, Level: level, Metric: r.metric, Value: st.value, Threshold: thr, Unit: r.unit, Advice: r.advice, SinceMS: st.since.UnixMilli()}
		if level == LevelCritical {
			crit = append(crit, a)
		} else {
			warn = append(warn, a)
		}
	}
	return append(crit, warn...)
}

func last(h []Sample) Sample { return h[len(h)-1] }

func defaultRules() []rule {
	return []rule{
		{id: "cpu_high", metric: "CPU 使用率", unit: "%", pct: true,
			advice:    "CPU 持续偏高：检查是否有请求突增或热点路径，必要时扩容或限流。",
			threshold: func(t domain.MetricThresholds) float64 { return float64(t.CPUPct) },
			eval: func(h []Sample, t domain.MetricThresholds) (float64, bool, bool) {
				v := last(h).Host.CPUPercent
				if v == nil {
					return 0, false, false
				}
				return *v, *v >= float64(t.CPUPct), true
			}},
		{id: "mem_high", metric: "内存使用率", unit: "%", pct: true,
			advice:    "内存接近上限：检查 goroutine/堆是否持续增长，或调大内存限额，避免被 OOM。",
			threshold: func(t domain.MetricThresholds) float64 { return float64(t.MemPct) },
			eval: func(h []Sample, t domain.MetricThresholds) (float64, bool, bool) {
				v := last(h).Host.MemPercent
				if v == nil {
					return 0, false, false
				}
				return *v, *v >= float64(t.MemPct), true
			}},
		{id: "goroutine_growth", metric: "goroutine 数增长（近约 3–5 分钟）", unit: "%",
			advice:    "goroutine 持续增长：可能存在泄漏或上游响应变慢导致请求堆积，建议抓取 goroutine profile 排查。",
			threshold: func(t domain.MetricThresholds) float64 { return float64(t.GoroutineGrowth) },
			eval: func(h []Sample, t domain.MetricThresholds) (float64, bool, bool) {
				const minHistory, floor = 36, 100 // 至少约 3 分钟历史；goroutine 数过小时不判定
				if len(h) < minHistory {
					return 0, false, false
				}
				old, cur := h[0].Runtime.Goroutines, last(h).Runtime.Goroutines
				if old <= 0 {
					return 0, false, false
				}
				g := float64(cur-old) * 100 / float64(old)
				return g, cur >= floor && g >= float64(t.GoroutineGrowth), true
			}},
		{id: "gc_pause", metric: "GC 最大暂停", unit: "ms",
			advice:    "GC 暂停偏长：堆较大或分配过于频繁，检查大对象/缓存，或调整 GOGC / 内存限额。",
			threshold: func(t domain.MetricThresholds) float64 { return float64(t.GCPauseMS) },
			eval: func(h []Sample, t domain.MetricThresholds) (float64, bool, bool) {
				v := last(h).Runtime.GCPauseMaxMS
				return v, v >= float64(t.GCPauseMS), true
			}},
		{id: "db_pool", metric: "数据库连接池使用率", unit: "%", pct: true,
			advice:    "连接池吃紧或有请求在等连接：可调大 DB_MAX_CONNS（需重启），或排查慢查询/长事务。",
			threshold: func(t domain.MetricThresholds) float64 { return float64(t.DBPoolPct) },
			eval: func(h []Sample, t domain.MetricThresholds) (float64, bool, bool) {
				s := last(h)
				if s.DB.Max <= 0 {
					return 0, false, false
				}
				return s.DB.UsagePercent, s.DB.UsagePercent >= float64(t.DBPoolPct) || s.DBWaitDelta > 0, true
			}},
		{id: "log_queue", metric: "调用日志队列使用率", unit: "%", pct: true,
			advice:    "日志写入跟不上：队列积压或已丢弃日志，检查数据库写入性能或调大 LOG_QUEUE_SIZE（需重启）。",
			threshold: func(t domain.MetricThresholds) float64 { return float64(t.LogQueuePct) },
			eval: func(h []Sample, t domain.MetricThresholds) (float64, bool, bool) {
				s := last(h)
				if s.Queue.Cap <= 0 {
					return 0, false, false
				}
				u := float64(s.Queue.Len) * 100 / float64(s.Queue.Cap)
				return u, u >= float64(t.LogQueuePct) || s.DroppedDelta > 0, true
			}},
		{id: "http_5xx", metric: "HTTP 5xx 占比（近 5 分钟）", unit: "%", pct: true,
			advice:    "服务端错误偏多：查看请求日志与服务日志中的错误详情，关注上游供应商与数据库状态。",
			threshold: func(t domain.MetricThresholds) float64 { return float64(t.HTTP5xxPct) },
			eval: func(h []Sample, t domain.MetricThresholds) (float64, bool, bool) {
				var reqs, errs int64
				for _, g := range last(h).HTTP.Groups {
					reqs += g.Requests5m
					errs += g.S5xx
				}
				if reqs < 20 { // 样本过少不判定
					return 0, false, false
				}
				v := float64(errs) * 100 / float64(reqs)
				return v, v >= float64(t.HTTP5xxPct), true
			}},
		{id: "saturation", metric: "并发与 P95 延迟同时上升（近 1 分钟 vs 前 1 分钟）", unit: "%",
			advice:    "并发上升同时延迟变差，可能已接近上游/本机处理上限：考虑限流、扩容或增加上游配额。",
			threshold: func(domain.MetricThresholds) float64 { return 50 },
			eval: func(h []Sample, _ domain.MetricThresholds) (float64, bool, bool) {
				const half = 12 // 12 次 × 5s = 1 分钟
				if len(h) < 2*half {
					return 0, false, false
				}
				older, newer := h[len(h)-2*half:len(h)-half], h[len(h)-half:]
				in1, in2 := avgInflight(older), avgInflight(newer)
				p1, ok1 := avgP95(older)
				p2, ok2 := avgP95(newer)
				if !ok1 || !ok2 || in1 <= 0 || p1 <= 0 {
					return 0, false, false
				}
				growth := (p2 - p1) * 100 / p1
				return growth, in2 >= 5 && in2 >= 1.5*in1 && p2 >= 1.5*p1, true
			}},
	}
}

func avgInflight(s []Sample) float64 {
	var sum float64
	for _, x := range s {
		sum += float64(x.CallInflight)
	}
	return sum / float64(len(s))
}

func avgP95(s []Sample) (float64, bool) {
	var sum float64
	var n int
	for _, x := range s {
		if x.CallP95MS != nil {
			sum += float64(*x.CallP95MS)
			n++
		}
	}
	if n == 0 {
		return 0, false
	}
	return sum / float64(n), true
}
