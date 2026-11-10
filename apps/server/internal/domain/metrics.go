package domain

// 实时指标快照类型：由 infra/metrics 产出，经 usecase 组装后由 HTTP 层输出。
// 指针字段为 nil 表示该指标当前不可获取或无样本（界面显示“—”）。

// CallWindow 某个时间窗口内的调用统计。
type CallWindow struct {
	Calls            int64
	Fails            int64
	Interrupted      int64
	Fallback         int64
	PromptTokens     int64
	CompletionTokens int64
	ErrorRate        *float64 // 失败数 / 调用数（0..1）；调用数为 0 时为 nil
	FallbackRate     *float64
	P50MS, P95MS     *int64 // 成功调用总耗时分位数
	P99MS            *int64
	TTFBP50MS        *int64 // 流式调用首字延迟分位数
	TTFBP95MS        *int64
}

// SeriesPoint 分钟级时间序列的一个点。
type SeriesPoint struct {
	TimeMS           int64 // 该分钟起点（Unix 毫秒）
	Calls            int64
	Fails            int64
	PromptTokens     int64
	CompletionTokens int64
	AvgConcurrency   float64
}

// EntityStatus 供应商/模型的实时状态。
type EntityStatus struct {
	ID        int64
	Inflight  int64
	Calls5m   int64
	ErrorRate *float64
	P95MS     *int64
}

// WorkspaceMetrics 单个工作空间的实时调用指标。
type WorkspaceMetrics struct {
	Inflight  int64
	QPS       float64
	W1        CallWindow
	W5        CallWindow
	W15       CallWindow
	Series    []SeriesPoint // 近 60 分钟，升序，长度固定 60
	Providers []EntityStatus
	Models    []EntityStatus
}

// GlobalCallStats 全局（跨工作空间）调用指标，供瓶颈诊断使用。
type GlobalCallStats struct {
	Inflight int64
	P95MS    *int64 // 近 5 分钟
}

// HostSnapshot 主机/容器负载。
type HostSnapshot struct {
	CPUPercent     *float64
	CPUBasis       string // container / host
	Load1          *float64
	Load5          *float64
	Load15         *float64
	MemUsedBytes   *uint64
	MemTotalBytes  *uint64
	MemPercent     *float64
	MemBasis       string // container / host
	SwapUsedBytes  *uint64
	SwapTotalBytes *uint64
	DiskPercent    *float64
	NetRxBPS       *float64
	NetTxBPS       *float64
}

// RuntimeSnapshot Go 运行时与进程。
type RuntimeSnapshot struct {
	Goroutines    int
	HeapAllocB    uint64
	HeapInuseB    uint64
	GCCount       uint32
	GCPauseMaxMS  float64 // 上一个采样间隔内的最大 GC 暂停
	FDs           *int
	UptimeSeconds int64
}

// HTTPGroupStats gin 某个路由组的 HTTP 负载。
type HTTPGroupStats struct {
	Name        string // gateway / admin / other
	Inflight    int64
	RPS         float64
	Requests5m  int64
	S2xx        int64
	S3xx        int64
	S4xx        int64
	S5xx        int64
	Rate5xx     *float64
	P50MS       *int64
	P95MS       *int64
	P99MS       *int64
	BytesPerSec float64
	Panics      int64 // 累计
}

// HTTPRouteStats 单个路由模板的近 5 分钟统计。
type HTTPRouteStats struct {
	Route    string
	Requests int64
	S5xx     int64
	P95MS    *int64
}

// HTTPSnapshot gin HTTP 层负载。
type HTTPSnapshot struct {
	Inflight int64
	Groups   []HTTPGroupStats
	Routes   []HTTPRouteStats // 近 5 分钟请求数最多的路由
}

// DBPoolSnapshot 数据库连接池。
type DBPoolSnapshot struct {
	Acquired     int32
	Idle         int32
	Max          int32
	UsagePercent float64
	WaitCount    int64 // 累计等待连接次数
	WaitDuration int64 // 累计等待时长（毫秒）
}

// LogQueueSnapshot 调用日志队列。
type LogQueueSnapshot struct {
	Len     int
	Cap     int
	Written int64
	Dropped int64
	Failed  int64
}

// Alert 一条性能瓶颈提示。
type Alert struct {
	Rule      string
	Level     string // warning / critical
	Metric    string
	Value     float64
	Threshold float64
	Unit      string
	Advice    string
	SinceMS   int64
}

// SystemSnapshot 进程级系统负载与诊断结果（仅超级管理员可见）。
type SystemSnapshot struct {
	SampledAtMS int64
	Host        HostSnapshot
	Runtime     RuntimeSnapshot
	HTTP        HTTPSnapshot
	DB          DBPoolSnapshot
	LogQueue    LogQueueSnapshot
	Alerts      []Alert
}

// MetricThresholds 诊断与异常判定阈值（来自系统设置，即时生效）。
type MetricThresholds struct {
	CPUPct           int
	MemPct           int
	DBPoolPct        int
	LogQueuePct      int
	GCPauseMS        int
	GoroutineGrowth  int
	HTTP5xxPct       int
	AbnormalMinCalls int
	AbnormalErrPct   int
}
