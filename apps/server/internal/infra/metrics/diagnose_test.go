package metrics

import (
	"testing"
	"time"

	"aione-llm-hub/server/internal/domain"
)

func fptr(v float64) *float64 { return &v }
func iptr(v int64) *int64     { return &v }

// feed 依次喂入样本（每次间隔 5s），返回最后一次 Evaluate 的提示。
func feed(e *Engine, th domain.MetricThresholds, samples ...Sample) []domain.Alert {
	var hist []Sample
	var out []domain.Alert
	at := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	for _, s := range samples {
		s.At = at
		at = at.Add(5 * time.Second)
		hist = append(hist, s)
		out = e.Evaluate(hist, th)
	}
	return out
}

func cpuSample(v float64) Sample { return Sample{Host: domain.HostSnapshot{CPUPercent: fptr(v)}} }

func find(alerts []domain.Alert, rule string) *domain.Alert {
	for i := range alerts {
		if alerts[i].Rule == rule {
			return &alerts[i]
		}
	}
	return nil
}

func TestCPUSustainedTriggers(t *testing.T) {
	a := feed(NewEngine(), DefaultThresholds(), cpuSample(90), cpuSample(92), cpuSample(91))
	al := find(a, "cpu_high")
	if al == nil || al.Value != 91 || al.Threshold != 85 || al.Level != LevelWarning {
		t.Fatalf("连续 3 次越线应触发警告: %+v", a)
	}
}

func TestSpikeDoesNotTrigger(t *testing.T) {
	a := feed(NewEngine(), DefaultThresholds(), cpuSample(40), cpuSample(95), cpuSample(40), cpuSample(40), cpuSample(40))
	if find(a, "cpu_high") != nil {
		t.Fatalf("瞬时尖峰不应触发: %+v", a)
	}
}

func TestClearsAfterRecovery(t *testing.T) {
	// 先连续 3 次越线触发，再连续 3 次回落才清除
	hist := []Sample{cpuSample(90), cpuSample(90), cpuSample(90)}
	at := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	for i := range hist {
		hist[i].At = at.Add(time.Duration(i) * 5 * time.Second)
	}
	e := NewEngine()
	for i := 1; i <= 3; i++ {
		e.Evaluate(hist[:i], DefaultThresholds())
	}
	var out []domain.Alert
	for i := 0; i < 3; i++ {
		s := cpuSample(30)
		s.At = at.Add(time.Duration(3+i) * 5 * time.Second)
		hist = append(hist, s)
		out = e.Evaluate(hist, DefaultThresholds())
		if i < 2 && find(out, "cpu_high") == nil {
			t.Fatalf("第 %d 次回落不应清除", i+1)
		}
	}
	if find(out, "cpu_high") != nil {
		t.Fatalf("连续 3 次回落后应清除: %+v", out)
	}
}

func TestCriticalByMidpoint(t *testing.T) {
	a := feed(NewEngine(), DefaultThresholds(), cpuSample(97), cpuSample(97), cpuSample(97)) // 阈值 85，中点 92.5
	if al := find(a, "cpu_high"); al == nil || al.Level != LevelCritical {
		t.Fatalf("超过中点应为严重: %+v", a)
	}
}

func TestCriticalByDuration(t *testing.T) {
	e := NewEngine()
	var hist []Sample
	at := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	var out []domain.Alert
	for i := 0; i < 70; i++ { // 70 × 5s ≈ 5.8 分钟
		s := cpuSample(88)
		s.At = at.Add(time.Duration(i) * 5 * time.Second)
		hist = append(hist, s)
		out = e.Evaluate(hist, DefaultThresholds())
	}
	if al := find(out, "cpu_high"); al == nil || al.Level != LevelCritical {
		t.Fatalf("持续超过 5 分钟应升级为严重: %+v", out)
	}
}

func TestNoAlertsWhenHealthy(t *testing.T) {
	a := feed(NewEngine(), DefaultThresholds(), cpuSample(10), cpuSample(10), cpuSample(10), cpuSample(10))
	if len(a) != 0 {
		t.Fatalf("健康时不应有提示: %+v", a)
	}
}

func TestThresholdChangeTakesEffect(t *testing.T) {
	th := DefaultThresholds()
	th.CPUPct = 70
	a := feed(NewEngine(), th, cpuSample(75), cpuSample(75), cpuSample(75))
	if find(a, "cpu_high") == nil {
		t.Fatalf("阈值调到 70 后 75%% 应触发: %+v", a)
	}
}

func TestUnavailableMetricNeverAlerts(t *testing.T) {
	a := feed(NewEngine(), DefaultThresholds(), Sample{}, Sample{}, Sample{}, Sample{})
	if find(a, "cpu_high") != nil || find(a, "mem_high") != nil {
		t.Fatalf("不可用指标不应触发: %+v", a)
	}
}

func TestDBPoolWaitTriggers(t *testing.T) {
	s := Sample{DB: domain.DBPoolSnapshot{Max: 10, Acquired: 3, UsagePercent: 30}, DBWaitDelta: 2}
	a := feed(NewEngine(), DefaultThresholds(), s, s, s)
	if find(a, "db_pool") == nil {
		t.Fatalf("有等待连接应触发: %+v", a)
	}
	full := Sample{DB: domain.DBPoolSnapshot{Max: 10, Acquired: 10, UsagePercent: 100}}
	a = feed(NewEngine(), DefaultThresholds(), full, full, full)
	if al := find(a, "db_pool"); al == nil || al.Level != LevelCritical {
		t.Fatalf("100%% 使用率应为严重: %+v", a)
	}
}

func TestLogQueueDroppedTriggers(t *testing.T) {
	s := Sample{Queue: domain.LogQueueSnapshot{Len: 10, Cap: 10000}, DroppedDelta: 5}
	a := feed(NewEngine(), DefaultThresholds(), s, s, s)
	if find(a, "log_queue") == nil {
		t.Fatalf("有丢弃日志应触发: %+v", a)
	}
}

func TestHTTP5xxNeedsMinSamples(t *testing.T) {
	few := Sample{HTTP: domain.HTTPSnapshot{Groups: []domain.HTTPGroupStats{{Requests5m: 10, S5xx: 10}}}}
	if a := feed(NewEngine(), DefaultThresholds(), few, few, few); find(a, "http_5xx") != nil {
		t.Fatalf("样本不足不应触发: %+v", a)
	}
	many := Sample{HTTP: domain.HTTPSnapshot{Groups: []domain.HTTPGroupStats{{Requests5m: 100, S5xx: 8}}}}
	if a := feed(NewEngine(), DefaultThresholds(), many, many, many); find(a, "http_5xx") == nil {
		t.Fatalf("5xx 占比 8%% 应触发: %+v", a)
	}
}

func TestGCPauseTriggers(t *testing.T) {
	s := Sample{Runtime: domain.RuntimeSnapshot{GCPauseMaxMS: 80}}
	if a := feed(NewEngine(), DefaultThresholds(), s, s, s); find(a, "gc_pause") == nil {
		t.Fatalf("GC 暂停 80ms 应触发: %+v", a)
	}
}

func TestGoroutineGrowth(t *testing.T) {
	var samples []Sample
	for i := 0; i < 40; i++ {
		g := 200
		if i >= 37 {
			g = 400 // 最近 3 次翻倍
		}
		samples = append(samples, Sample{Runtime: domain.RuntimeSnapshot{Goroutines: g}})
	}
	if a := feed(NewEngine(), DefaultThresholds(), samples...); find(a, "goroutine_growth") == nil {
		t.Fatalf("goroutine 翻倍应触发: %+v", a)
	}
	var small []Sample
	for i := 0; i < 40; i++ { // 数量很少时不判定
		g := 10
		if i >= 37 {
			g = 40
		}
		small = append(small, Sample{Runtime: domain.RuntimeSnapshot{Goroutines: g}})
	}
	if a := feed(NewEngine(), DefaultThresholds(), small...); find(a, "goroutine_growth") != nil {
		t.Fatalf("goroutine 数过小不应触发: %+v", a)
	}
}

func TestSaturation(t *testing.T) {
	var samples []Sample
	for i := 0; i < 30; i++ {
		s := Sample{CallInflight: 4, CallP95MS: iptr(500)}
		if i >= 18 {
			s = Sample{CallInflight: 10, CallP95MS: iptr(1200)}
		}
		samples = append(samples, s)
	}
	if a := feed(NewEngine(), DefaultThresholds(), samples...); find(a, "saturation") == nil {
		t.Fatalf("并发与 P95 同时上升应触发: %+v", a)
	}
	var onlyConc []Sample
	for i := 0; i < 30; i++ {
		s := Sample{CallInflight: 4, CallP95MS: iptr(500)}
		if i >= 18 {
			s = Sample{CallInflight: 10, CallP95MS: iptr(520)}
		}
		onlyConc = append(onlyConc, s)
	}
	if a := feed(NewEngine(), DefaultThresholds(), onlyConc...); find(a, "saturation") != nil {
		t.Fatalf("仅并发上升延迟平稳不应触发: %+v", a)
	}
}

func TestCriticalSortedFirst(t *testing.T) {
	s := Sample{Host: domain.HostSnapshot{CPUPercent: fptr(88), MemPercent: fptr(99)}}
	a := feed(NewEngine(), DefaultThresholds(), s, s, s)
	if len(a) != 2 || a[0].Rule != "mem_high" || a[0].Level != LevelCritical || a[1].Level != LevelWarning {
		t.Fatalf("严重应排在警告之前: %+v", a)
	}
}
