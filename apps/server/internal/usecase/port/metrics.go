package port

import "aione-llm-hub/server/internal/domain"

// CallTracker 跟踪一次网关调用的生命周期：开始即计入并发，Finish 时回收并汇总结果。
type CallTracker interface {
	// SetTarget 记录当前尝试的供应商/模型（降级时会再次调用）。
	SetTarget(providerID, modelID int64)
	// Finish 以调用的末态事件结束跟踪；幂等。
	Finish(ev *domain.CallEvent)
}

// CallMetrics 网关调用的实时指标记录端。实现必须非阻塞、永不使调用失败。
type CallMetrics interface {
	BeginCall(workspaceID int64) CallTracker
}

// NopCallMetrics 不采集指标。
type NopCallMetrics struct{}

type nopTracker struct{}

func (nopTracker) SetTarget(int64, int64)   {}
func (nopTracker) Finish(*domain.CallEvent) {}

func (NopCallMetrics) BeginCall(int64) CallTracker { return nopTracker{} }

// MetricsReader 实时指标读取端。
type MetricsReader interface {
	Workspace(workspaceID int64) domain.WorkspaceMetrics
	Global() domain.GlobalCallStats
}

// SystemMetricsReader 系统级（进程）指标读取端。
type SystemMetricsReader interface {
	System() domain.SystemSnapshot
}
