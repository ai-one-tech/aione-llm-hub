package http

import (
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/admin"
	"aione-llm-hub/server/internal/usecase/port"
)

// CallLogItemDTO 日志列表项。
type CallLogItemDTO struct {
	ID               int64     `json:"id"`
	ApiKeyID         int64     `json:"apiKeyId"`
	ApiKeyName       string    `json:"apiKeyName"`
	ApiKeyMasked     string    `json:"apiKeyMasked"`
	TraceID          string    `json:"traceId"`
	CreatedAt        time.Time `json:"createdAt"`
	EntryType        string    `json:"entryType"`
	BizID            string    `json:"bizId"`
	Source           string    `json:"source"`
	ClientIP         string    `json:"clientIp"` // 请求方来源 IP，历史日志为空
	SceneID          int64     `json:"sceneId"`
	SceneCode        string    `json:"sceneCode"`
	SceneVersionID   int64     `json:"sceneVersionId"`
	VersionNo        int32     `json:"versionNo"`
	ModelID          int64     `json:"modelId"`
	Status           string    `json:"status"`
	PromptTokens     int32     `json:"promptTokens"`
	CompletionTokens int32     `json:"completionTokens"`
	LatencyMs        int64     `json:"latencyMs"`
	FallbackUsed     bool      `json:"fallbackUsed"`
	UsageEstimated   bool      `json:"usageEstimated"`
	Stream           bool      `json:"stream"`
	Cost             float64   `json:"cost"` // 费用（元），写入时固化
}

// CallLogPageDTO 分页结果。
type CallLogPageDTO struct {
	Total    int64            `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"pageSize"`
	Items    []CallLogItemDTO `json:"items"`
}

// CallLogDetailDTO 日志详情：含输入变量、渲染后提示词与响应。
// CallLogPriceDTO 调用当时的单价快照（元 / 百万 token，缓存价已解析回落）。
type CallLogPriceDTO struct {
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheHit   float64 `json:"cacheHit"`
	CacheWrite float64 `json:"cacheWrite"`
}

type CallLogDetailDTO struct {
	CallLogItemDTO
	CachedTokens       int32                  `json:"cachedTokens"`
	CacheWriteTokens   int32                  `json:"cacheWriteTokens"`
	Price              CallLogPriceDTO        `json:"price"`
	APIPath            string                 `json:"apiPath"`
	SceneName          string                 `json:"sceneName"`
	InputVars          map[string]any         `json:"inputVars"`
	Images             []domain.ImageRef      `json:"images"`
	RenderedMessages   []domain.PromptMessage `json:"renderedMessages"`
	Response           string                 `json:"response"`
	ClientRequest      string                 `json:"clientRequest"`
	RawRequest         string                 `json:"rawRequest"`
	RawResponse        string                 `json:"rawResponse"`
	RawRequestPath     string                 `json:"rawRequestPath"`
	RawRequestHeaders  map[string]string      `json:"rawRequestHeaders"`
	RawResponseStatus  int                    `json:"rawResponseStatus"`
	RawResponseHeaders map[string]string      `json:"rawResponseHeaders"`
	ErrorMsg           string                 `json:"errorMsg"`
}

func toLogItemDTO(i *domain.CallLogItem) CallLogItemDTO {
	return CallLogItemDTO{
		ID: i.ID, ApiKeyID: i.ApiKeyID, ApiKeyName: i.ApiKeyName, ApiKeyMasked: maskApiKey(i.ApiKeyValue), TraceID: i.TraceID, CreatedAt: i.CreatedAt, EntryType: i.EntryType, BizID: i.BizID, Source: i.Source, ClientIP: i.ClientIP,
		SceneID: i.SceneID, SceneCode: i.SceneCode, SceneVersionID: i.SceneVersionID, VersionNo: i.VersionNo,
		ModelID: i.ModelID, Status: i.Status, PromptTokens: i.PromptTokens, CompletionTokens: i.CompletionTokens,
		LatencyMs: i.LatencyMS, FallbackUsed: i.FallbackUsed, UsageEstimated: i.UsageEstimated, Stream: i.Stream, Cost: i.Cost,
	}
}

func maskApiKey(k string) string {
	if k == "" {
		return ""
	}
	return maskKey(k)
}

type callLogHandler struct{ uc *admin.CallLogUsecase }

func optInt64(c *gin.Context, name string) (*int64, error) {
	raw := c.Query(name)
	if raw == "" {
		return nil, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil, apperr.BadRequest(name + " 非法")
	}
	return &v, nil
}

func optTime(c *gin.Context, name string) (time.Time, error) {
	raw := c.Query(name)
	if raw == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, apperr.BadRequest(name + " 需为 RFC3339 时间")
	}
	return t, nil
}

func optInt(c *gin.Context, name string) int {
	v, _ := strconv.Atoi(c.Query(name))
	return v
}

// search 日志检索
//
//	@Summary		调用日志组合检索
//	@Description	不传时间范围则查询全部，显式指定开始时间时最大跨度 30 天
//	@Tags			admin-calllog
//	@Produce		json
//	@Param			X-Workspace-Id	header		int		true	"当前工作空间"
//	@Param			from			query		string	false	"开始时间 RFC3339（含）"
//	@Param			to				query		string	false	"结束时间 RFC3339（不含）"
//	@Param			sceneCode		query		string	false	"场景编码"
//	@Param			versionId		query		int		false	"Scene 版本 ID"
//	@Param			modelId			query		int		false	"模型 ID"
//	@Param			status			query		string	false	"success/failed/interrupted"
//	@Param			entryType		query		string	false	"invoke/openai"
//	@Param			apiKeyId		query		int		false	"API Key ID"
//	@Param			clientIp		query		string	false	"来源 IP（精确匹配）"
//	@Param			traceId			query		string	false	"traceId"
//	@Param			bizId			query		string	false	"业务 ID"
//	@Param			page			query		int		false	"页码，默认 1"
//	@Param			pageSize		query		int		false	"每页条数，默认 20，最大 500"
//	@Success		200				{object}	CallLogPageDTO
//	@Router			/api/admin/call-logs [get]
func (h *callLogHandler) search(c *gin.Context) {
	from, err := optTime(c, "from")
	if err != nil {
		fail(c, err)
		return
	}
	to, err := optTime(c, "to")
	if err != nil {
		fail(c, err)
		return
	}
	versionID, err := optInt64(c, "versionId")
	if err != nil {
		fail(c, err)
		return
	}
	modelID, err := optInt64(c, "modelId")
	if err != nil {
		fail(c, err)
		return
	}
	apiKeyID, err := optInt64(c, "apiKeyId")
	if err != nil {
		fail(c, err)
		return
	}
	f := port.CallLogFilter{
		From: from, To: to, ApiKeyID: apiKeyID, SceneCode: c.Query("sceneCode"), VersionID: versionID, ModelID: modelID,
		Status: c.Query("status"), EntryType: c.Query("entryType"), Source: c.Query("source"), TraceID: c.Query("traceId"), BizID: c.Query("bizId"), ClientIP: strings.TrimSpace(c.Query("clientIp")),
		Page: optInt(c, "page"), PageSize: optInt(c, "pageSize"),
	}
	items, total, err := h.uc.Search(c.Request.Context(), f)
	if err != nil {
		fail(c, err)
		return
	}
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 20
	} else if f.PageSize > 500 {
		f.PageSize = 500
	}
	out := make([]CallLogItemDTO, 0, len(items))
	for i := range items {
		out = append(out, toLogItemDTO(&items[i]))
	}
	c.JSON(200, CallLogPageDTO{Total: total, Page: f.Page, PageSize: f.PageSize, Items: out})
}

// get 日志详情
//
//	@Summary	调用日志详情
//	@Tags		admin-calllog
//	@Produce	json
//	@Param		X-Workspace-Id	header		int	true	"当前工作空间"
//	@Param		id				path		int	true	"日志 ID"
//	@Success	200				{object}	CallLogDetailDTO
//	@Failure	404				{object}	ErrorResponse
//	@Router		/api/admin/call-logs/{id} [get]
func (h *callLogHandler) get(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	d, err := h.uc.Get(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, CallLogDetailDTO{
		CallLogItemDTO: toLogItemDTO(&d.CallLogItem), APIPath: d.APIPath, SceneName: d.SceneName, InputVars: d.InputVars, Images: d.Images,
		RenderedMessages: d.RenderedMessages, Response: d.Response, ClientRequest: d.ClientRequest, RawRequest: d.RawRequest, RawResponse: d.RawResponse,
		RawRequestPath: d.RawRequestPath, RawRequestHeaders: d.RawRequestHeaders, RawResponseStatus: d.RawResponseStatus, RawResponseHeaders: d.RawResponseHeaders, ErrorMsg: d.ErrorMsg,
		CachedTokens: d.CachedTokens, CacheWriteTokens: d.CacheWriteTokens,
		Price: CallLogPriceDTO{Input: d.Price.Input, Output: d.Price.Output, CacheHit: d.Price.CacheHit, CacheWrite: d.Price.CacheWrite},
	})
}

// ---- 用量 ----

// UsagePointDTO 趋势中的一天。
type UsagePointDTO struct {
	Date             string  `json:"date"`
	CallCount        int64   `json:"callCount"`
	FailCount        int64   `json:"failCount"`
	PromptTokens     int64   `json:"promptTokens"`
	CompletionTokens int64   `json:"completionTokens"`
	TotalTokens      int64   `json:"totalTokens"`
	Cost             float64 `json:"cost"` // 费用（元）
}

// UsageRankDTO 排行项。
type UsageRankDTO struct {
	ID               int64   `json:"id"` // 来源 IP 维度下恒为 0，以 label 为准
	Label            string  `json:"label"`
	Desc             string  `json:"desc"` // 中文描述：Scene 名称 / 模型所属供应商
	CallCount        int64   `json:"callCount"`
	FailCount        int64   `json:"failCount"`
	PromptTokens     int64   `json:"promptTokens"`
	CompletionTokens int64   `json:"completionTokens"`
	TotalTokens      int64   `json:"totalTokens"`
	Cost             float64 `json:"cost"` // 费用（元）
}

type usageHandler struct{ uc *admin.UsageUsecase }

func optDate(c *gin.Context, name string) (time.Time, error) {
	raw := c.Query(name)
	if raw == "" {
		return time.Time{}, nil
	}
	t, err := time.ParseInLocation("2006-01-02", raw, time.Local)
	if err != nil {
		return time.Time{}, apperr.BadRequest(name + " 需为 YYYY-MM-DD")
	}
	return t, nil
}

// trend 用量趋势
//
//	@Summary	每日用量趋势（无数据日期补 0）
//	@Tags		admin-usage
//	@Produce	json
//	@Param		X-Workspace-Id	header	int		true	"当前工作空间"
//	@Param		from			query	string	false	"开始日期 YYYY-MM-DD，默认 6 天前"
//	@Param		to				query	string	false	"结束日期 YYYY-MM-DD，默认今天"
//	@Param		sceneId			query	int		false	"按 Scene 过滤"
//	@Success	200				{array}	UsagePointDTO
//	@Router		/api/admin/usage/trend [get]
func (h *usageHandler) trend(c *gin.Context) {
	from, err := optDate(c, "from")
	if err != nil {
		fail(c, err)
		return
	}
	to, err := optDate(c, "to")
	if err != nil {
		fail(c, err)
		return
	}
	sceneID, err := optInt64(c, "sceneId")
	if err != nil {
		fail(c, err)
		return
	}
	rows, err := h.uc.Trend(c.Request.Context(), from, to, sceneID)
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]UsagePointDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, UsagePointDTO{Date: r.Date, CallCount: r.CallCount, FailCount: r.FailCount,
			PromptTokens: r.PromptTokens, CompletionTokens: r.CompletionTokens, TotalTokens: r.TotalTokens, Cost: r.Cost})
	}
	c.JSON(200, out)
}

// rank 用量排行
//
//	@Summary	按维度的用量排行（默认按 token 降序，sort=cost 按费用降序）
//	@Tags		admin-usage
//	@Produce	json
//	@Param		X-Workspace-Id	header	int		true	"当前工作空间"
//	@Param		by				query	string	true	"scene/version/model/apiKey/clientIp"
//	@Param		from			query	string	false	"开始日期 YYYY-MM-DD"
//	@Param		to				query	string	false	"结束日期 YYYY-MM-DD"
//	@Param		limit			query	int		false	"条数，默认 10，最大 100"
//	@Param		sort			query	string	false	"排序：token（默认）/ cost"
//	@Success	200				{array}	UsageRankDTO
//	@Router		/api/admin/usage/rank [get]
func (h *usageHandler) rank(c *gin.Context) {
	from, err := optDate(c, "from")
	if err != nil {
		fail(c, err)
		return
	}
	to, err := optDate(c, "to")
	if err != nil {
		fail(c, err)
		return
	}
	rows, err := h.uc.Rank(c.Request.Context(), c.Query("by"), from, to, optInt(c, "limit"), c.Query("sort"))
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]UsageRankDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, UsageRankDTO{ID: r.KeyID, Label: r.Label, Desc: r.Desc, CallCount: r.CallCount, FailCount: r.FailCount,
			PromptTokens: r.PromptTokens, CompletionTokens: r.CompletionTokens, TotalTokens: r.TotalTokens, Cost: r.Cost})
	}
	c.JSON(200, out)
}

// ---- 实时监控 ----

// RealtimeWindowDTO 某个时间窗口内的调用统计；比率与分位数为 null 表示无样本。
type RealtimeWindowDTO struct {
	Calls            int64    `json:"calls"`
	FailCount        int64    `json:"failCount"`
	Interrupted      int64    `json:"interrupted"`
	FallbackCount    int64    `json:"fallbackCount"`
	PromptTokens     int64    `json:"promptTokens"`
	CompletionTokens int64    `json:"completionTokens"`
	ErrorRate        *float64 `json:"errorRate"`
	FallbackRate     *float64 `json:"fallbackRate"`
	P50Ms            *int64   `json:"p50Ms"`
	P95Ms            *int64   `json:"p95Ms"`
	P99Ms            *int64   `json:"p99Ms"`
	TtfbP50Ms        *int64   `json:"ttfbP50Ms"`
	TtfbP95Ms        *int64   `json:"ttfbP95Ms"`
}

// RealtimePointDTO 近 60 分钟分钟级序列的一个点。
type RealtimePointDTO struct {
	TimeMs           int64   `json:"timeMs"`
	Calls            int64   `json:"calls"`
	FailCount        int64   `json:"failCount"`
	PromptTokens     int64   `json:"promptTokens"`
	CompletionTokens int64   `json:"completionTokens"`
	AvgConcurrency   float64 `json:"avgConcurrency"`
}

// RealtimeEntityDTO 供应商/模型实时状态。
type RealtimeEntityDTO struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Desc      string   `json:"desc"` // 模型所属供应商
	Inflight  int64    `json:"inflight"`
	Calls5m   int64    `json:"calls5m"`
	ErrorRate *float64 `json:"errorRate"`
	P95Ms     *int64   `json:"p95Ms"`
	Abnormal  bool     `json:"abnormal"`
}

// RealtimeHostDTO 主机/容器负载；字段为 null 表示当前平台不可获取。
type RealtimeHostDTO struct {
	CPUPercent     *float64 `json:"cpuPercent"`
	CPUBasis       string   `json:"cpuBasis" enums:"container,host,"`
	Load1          *float64 `json:"load1"`
	Load5          *float64 `json:"load5"`
	Load15         *float64 `json:"load15"`
	MemUsedBytes   *uint64  `json:"memUsedBytes"`
	MemTotalBytes  *uint64  `json:"memTotalBytes"`
	MemPercent     *float64 `json:"memPercent"`
	MemBasis       string   `json:"memBasis" enums:"container,host,"`
	SwapUsedBytes  *uint64  `json:"swapUsedBytes"`
	SwapTotalBytes *uint64  `json:"swapTotalBytes"`
	DiskPercent    *float64 `json:"diskPercent"`
	NetRxBps       *float64 `json:"netRxBps"`
	NetTxBps       *float64 `json:"netTxBps"`
}

// RealtimeRuntimeDTO Go 运行时。
type RealtimeRuntimeDTO struct {
	Goroutines    int     `json:"goroutines"`
	HeapAllocB    uint64  `json:"heapAllocBytes"`
	HeapInuseB    uint64  `json:"heapInuseBytes"`
	GCCount       uint32  `json:"gcCount"`
	GCPauseMaxMs  float64 `json:"gcPauseMaxMs"`
	FDs           *int    `json:"fds"`
	UptimeSeconds int64   `json:"uptimeSeconds"`
}

// RealtimeHTTPGroupDTO gin 某个路由组的负载。
type RealtimeHTTPGroupDTO struct {
	Name        string   `json:"name" enums:"gateway,admin,other"`
	Inflight    int64    `json:"inflight"`
	Rps         float64  `json:"rps"`
	Requests5m  int64    `json:"requests5m"`
	S2xx        int64    `json:"s2xx"`
	S3xx        int64    `json:"s3xx"`
	S4xx        int64    `json:"s4xx"`
	S5xx        int64    `json:"s5xx"`
	Rate5xx     *float64 `json:"rate5xx"`
	P50Ms       *int64   `json:"p50Ms"`
	P95Ms       *int64   `json:"p95Ms"`
	P99Ms       *int64   `json:"p99Ms"`
	BytesPerSec float64  `json:"bytesPerSec"`
	Panics      int64    `json:"panics"`
}

// RealtimeRouteDTO 单个路由模板近 5 分钟统计。
type RealtimeRouteDTO struct {
	Route    string `json:"route"`
	Requests int64  `json:"requests"`
	S5xx     int64  `json:"s5xx"`
	P95Ms    *int64 `json:"p95Ms"`
}

// RealtimeHTTPDTO gin HTTP 层负载。
type RealtimeHTTPDTO struct {
	Inflight int64                  `json:"inflight"`
	Groups   []RealtimeHTTPGroupDTO `json:"groups"`
	Routes   []RealtimeRouteDTO     `json:"routes"`
}

// RealtimeDBDTO 数据库连接池。
type RealtimeDBDTO struct {
	Acquired       int32   `json:"acquired"`
	Idle           int32   `json:"idle"`
	Max            int32   `json:"max"`
	UsagePercent   float64 `json:"usagePercent"`
	WaitCount      int64   `json:"waitCount"`
	WaitDurationMs int64   `json:"waitDurationMs"`
}

// RealtimeLogQueueDTO 调用日志队列。
type RealtimeLogQueueDTO struct {
	Len     int   `json:"len"`
	Cap     int   `json:"cap"`
	Written int64 `json:"written"`
	Dropped int64 `json:"dropped"`
	Failed  int64 `json:"failed"`
}

// RealtimeAlertDTO 一条性能瓶颈提示。
type RealtimeAlertDTO struct {
	Rule      string  `json:"rule"`
	Level     string  `json:"level" enums:"warning,critical"`
	Metric    string  `json:"metric"`
	Value     float64 `json:"value"`
	Threshold float64 `json:"threshold"`
	Unit      string  `json:"unit"`
	Advice    string  `json:"advice"`
	SinceMs   int64   `json:"sinceMs"`
}

// RealtimeSystemDTO 进程级系统负载与诊断，仅超级管理员可见。
type RealtimeSystemDTO struct {
	SampledAtMs int64               `json:"sampledAtMs"` // 0 表示尚无采样
	Host        RealtimeHostDTO     `json:"host"`
	Runtime     RealtimeRuntimeDTO  `json:"runtime"`
	HTTP        RealtimeHTTPDTO     `json:"http"`
	DB          RealtimeDBDTO       `json:"db"`
	LogQueue    RealtimeLogQueueDTO `json:"logQueue"`
	Alerts      []RealtimeAlertDTO  `json:"alerts"`
}

// RealtimeResponse 实时监控快照。
type RealtimeResponse struct {
	ServerTimeMs  int64               `json:"serverTimeMs"`
	UptimeSeconds int64               `json:"uptimeSeconds"` // 实时指标统计起点（服务启动以来）
	TodayCalls    int64               `json:"todayCalls"`
	Inflight      int64               `json:"inflight"`
	Qps           float64             `json:"qps"`
	W1            RealtimeWindowDTO   `json:"w1"`
	W5            RealtimeWindowDTO   `json:"w5"`
	W15           RealtimeWindowDTO   `json:"w15"`
	Series        []RealtimePointDTO  `json:"series"`
	Providers     []RealtimeEntityDTO `json:"providers"`
	Models        []RealtimeEntityDTO `json:"models"`
	System        *RealtimeSystemDTO  `json:"system,omitempty"`
}

type realtimeHandler struct{ uc *admin.RealtimeUsecase }

// get 实时监控
//
//	@Summary	实时监控快照（并发/QPS/错误率/延迟/供应商与模型状态；超级管理员额外返回系统与框架负载及瓶颈提示）
//	@Tags		admin-usage
//	@Produce	json
//	@Param		X-Workspace-Id	header		int	true	"当前工作空间"
//	@Success	200				{object}	RealtimeResponse
//	@Failure	401				{object}	ErrorResponse
//	@Router		/api/admin/usage/realtime [get]
func (h *realtimeHandler) get(c *gin.Context) {
	r, err := h.uc.Get(c.Request.Context(), callerIsSuper(c))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toRealtimeResponse(r))
}

func toWindowDTO(w domain.CallWindow) RealtimeWindowDTO {
	return RealtimeWindowDTO{Calls: w.Calls, FailCount: w.Fails, Interrupted: w.Interrupted, FallbackCount: w.Fallback,
		PromptTokens: w.PromptTokens, CompletionTokens: w.CompletionTokens, ErrorRate: w.ErrorRate, FallbackRate: w.FallbackRate,
		P50Ms: w.P50MS, P95Ms: w.P95MS, P99Ms: w.P99MS, TtfbP50Ms: w.TTFBP50MS, TtfbP95Ms: w.TTFBP95MS}
}

func toEntityDTOs(in []admin.EntityView) []RealtimeEntityDTO {
	out := make([]RealtimeEntityDTO, 0, len(in))
	for _, e := range in {
		out = append(out, RealtimeEntityDTO{ID: e.ID, Name: e.Name, Desc: e.Desc, Inflight: e.Inflight, Calls5m: e.Calls5m,
			ErrorRate: e.ErrorRate, P95Ms: e.P95MS, Abnormal: e.Abnormal})
	}
	return out
}

func toRealtimeResponse(r *admin.RealtimeResult) RealtimeResponse {
	w := r.Workspace
	series := make([]RealtimePointDTO, 0, len(w.Series))
	for _, p := range w.Series {
		series = append(series, RealtimePointDTO{TimeMs: p.TimeMS, Calls: p.Calls, FailCount: p.Fails,
			PromptTokens: p.PromptTokens, CompletionTokens: p.CompletionTokens, AvgConcurrency: p.AvgConcurrency})
	}
	out := RealtimeResponse{
		ServerTimeMs: r.ServerTimeMS, UptimeSeconds: r.UptimeSeconds, TodayCalls: r.TodayCalls,
		Inflight: w.Inflight, Qps: w.QPS, W1: toWindowDTO(w.W1), W5: toWindowDTO(w.W5), W15: toWindowDTO(w.W15),
		Series: series, Providers: toEntityDTOs(r.Providers), Models: toEntityDTOs(r.Models),
	}
	if r.System != nil {
		s := toSystemDTO(*r.System)
		out.System = &s
	}
	return out
}

func toSystemDTO(s domain.SystemSnapshot) RealtimeSystemDTO {
	h, rt := s.Host, s.Runtime
	groups := make([]RealtimeHTTPGroupDTO, 0, len(s.HTTP.Groups))
	for _, g := range s.HTTP.Groups {
		groups = append(groups, RealtimeHTTPGroupDTO{Name: g.Name, Inflight: g.Inflight, Rps: g.RPS, Requests5m: g.Requests5m,
			S2xx: g.S2xx, S3xx: g.S3xx, S4xx: g.S4xx, S5xx: g.S5xx, Rate5xx: g.Rate5xx,
			P50Ms: g.P50MS, P95Ms: g.P95MS, P99Ms: g.P99MS, BytesPerSec: g.BytesPerSec, Panics: g.Panics})
	}
	routes := make([]RealtimeRouteDTO, 0, len(s.HTTP.Routes))
	for _, r := range s.HTTP.Routes {
		routes = append(routes, RealtimeRouteDTO{Route: r.Route, Requests: r.Requests, S5xx: r.S5xx, P95Ms: r.P95MS})
	}
	alerts := make([]RealtimeAlertDTO, 0, len(s.Alerts))
	for _, a := range s.Alerts {
		alerts = append(alerts, RealtimeAlertDTO{Rule: a.Rule, Level: a.Level, Metric: a.Metric, Value: a.Value,
			Threshold: a.Threshold, Unit: a.Unit, Advice: a.Advice, SinceMs: a.SinceMS})
	}
	return RealtimeSystemDTO{
		SampledAtMs: s.SampledAtMS,
		Host: RealtimeHostDTO{CPUPercent: h.CPUPercent, CPUBasis: h.CPUBasis, Load1: h.Load1, Load5: h.Load5, Load15: h.Load15,
			MemUsedBytes: h.MemUsedBytes, MemTotalBytes: h.MemTotalBytes, MemPercent: h.MemPercent, MemBasis: h.MemBasis,
			SwapUsedBytes: h.SwapUsedBytes, SwapTotalBytes: h.SwapTotalBytes, DiskPercent: h.DiskPercent,
			NetRxBps: h.NetRxBPS, NetTxBps: h.NetTxBPS},
		Runtime: RealtimeRuntimeDTO{Goroutines: rt.Goroutines, HeapAllocB: rt.HeapAllocB, HeapInuseB: rt.HeapInuseB,
			GCCount: rt.GCCount, GCPauseMaxMs: rt.GCPauseMaxMS, FDs: rt.FDs, UptimeSeconds: rt.UptimeSeconds},
		HTTP:     RealtimeHTTPDTO{Inflight: s.HTTP.Inflight, Groups: groups, Routes: routes},
		DB:       RealtimeDBDTO{Acquired: s.DB.Acquired, Idle: s.DB.Idle, Max: s.DB.Max, UsagePercent: s.DB.UsagePercent, WaitCount: s.DB.WaitCount, WaitDurationMs: s.DB.WaitDuration},
		LogQueue: RealtimeLogQueueDTO{Len: s.LogQueue.Len, Cap: s.LogQueue.Cap, Written: s.LogQueue.Written, Dropped: s.LogQueue.Dropped, Failed: s.LogQueue.Failed},
		Alerts:   alerts,
	}
}
