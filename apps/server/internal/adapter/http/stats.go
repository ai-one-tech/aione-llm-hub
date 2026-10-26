package http

import (
	"strconv"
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
}

// CallLogPageDTO 分页结果。
type CallLogPageDTO struct {
	Total    int64            `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"pageSize"`
	Items    []CallLogItemDTO `json:"items"`
}

// CallLogDetailDTO 日志详情：含输入变量、渲染后提示词与响应。
type CallLogDetailDTO struct {
	CallLogItemDTO
	APIPath            string                 `json:"apiPath"`
	SceneName          string                 `json:"sceneName"`
	InputVars          map[string]any         `json:"inputVars"`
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
		ID: i.ID, ApiKeyID: i.ApiKeyID, ApiKeyName: i.ApiKeyName, ApiKeyMasked: maskApiKey(i.ApiKeyValue), TraceID: i.TraceID, CreatedAt: i.CreatedAt, EntryType: i.EntryType, BizID: i.BizID, Source: i.Source,
		SceneID: i.SceneID, SceneCode: i.SceneCode, SceneVersionID: i.SceneVersionID, VersionNo: i.VersionNo,
		ModelID: i.ModelID, Status: i.Status, PromptTokens: i.PromptTokens, CompletionTokens: i.CompletionTokens,
		LatencyMs: i.LatencyMS, FallbackUsed: i.FallbackUsed, UsageEstimated: i.UsageEstimated, Stream: i.Stream,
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
		Status: c.Query("status"), EntryType: c.Query("entryType"), Source: c.Query("source"), TraceID: c.Query("traceId"), BizID: c.Query("bizId"),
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
		CallLogItemDTO: toLogItemDTO(&d.CallLogItem), APIPath: d.APIPath, SceneName: d.SceneName, InputVars: d.InputVars,
		RenderedMessages: d.RenderedMessages, Response: d.Response, ClientRequest: d.ClientRequest, RawRequest: d.RawRequest, RawResponse: d.RawResponse,
		RawRequestPath: d.RawRequestPath, RawRequestHeaders: d.RawRequestHeaders, RawResponseStatus: d.RawResponseStatus, RawResponseHeaders: d.RawResponseHeaders, ErrorMsg: d.ErrorMsg,
	})
}

// ---- 用量 ----

// UsagePointDTO 趋势中的一天。
type UsagePointDTO struct {
	Date             string `json:"date"`
	CallCount        int64  `json:"callCount"`
	FailCount        int64  `json:"failCount"`
	PromptTokens     int64  `json:"promptTokens"`
	CompletionTokens int64  `json:"completionTokens"`
	TotalTokens      int64  `json:"totalTokens"`
}

// UsageRankDTO 排行项。
type UsageRankDTO struct {
	ID               int64  `json:"id"`
	Label            string `json:"label"`
	Desc             string `json:"desc"` // 中文描述：Scene 名称 / 模型所属供应商
	CallCount        int64  `json:"callCount"`
	FailCount        int64  `json:"failCount"`
	PromptTokens     int64  `json:"promptTokens"`
	CompletionTokens int64  `json:"completionTokens"`
	TotalTokens      int64  `json:"totalTokens"`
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
			PromptTokens: r.PromptTokens, CompletionTokens: r.CompletionTokens, TotalTokens: r.TotalTokens})
	}
	c.JSON(200, out)
}

// rank 用量排行
//
//	@Summary	按维度的用量排行（按 token 降序）
//	@Tags		admin-usage
//	@Produce	json
//	@Param		X-Workspace-Id	header	int		true	"当前工作空间"
//	@Param		by				query	string	true	"scene/version/model/apiKey"
//	@Param		from			query	string	false	"开始日期 YYYY-MM-DD"
//	@Param		to				query	string	false	"结束日期 YYYY-MM-DD"
//	@Param		limit			query	int		false	"条数，默认 10，最大 100"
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
	rows, err := h.uc.Rank(c.Request.Context(), c.Query("by"), from, to, optInt(c, "limit"))
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]UsageRankDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, UsageRankDTO{ID: r.KeyID, Label: r.Label, Desc: r.Desc, CallCount: r.CallCount, FailCount: r.FailCount,
			PromptTokens: r.PromptTokens, CompletionTokens: r.CompletionTokens, TotalTokens: r.TotalTokens})
	}
	c.JSON(200, out)
}
