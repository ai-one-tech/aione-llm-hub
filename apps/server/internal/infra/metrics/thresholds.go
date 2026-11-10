package metrics

import "aione-llm-hub/server/internal/domain"

// DefaultThresholds 诊断与异常判定的默认阈值（与系统设置默认值一致）。
func DefaultThresholds() domain.MetricThresholds {
	return domain.MetricThresholds{
		CPUPct: 85, MemPct: 85, DBPoolPct: 90, LogQueuePct: 80, GCPauseMS: 50,
		GoroutineGrowth: 50, HTTP5xxPct: 5, AbnormalMinCalls: 10, AbnormalErrPct: 20,
	}
}
