package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/secret"
	"aione-llm-hub/server/internal/usecase/admin"
	"aione-llm-hub/server/internal/usecase/port"
)

// clMaxText 详情中单个大文本字段的最大字节数，超出则截断。
const clMaxText = 32 * 1024

// clItemView 日志列表项输出：Key 仅脱敏值，字段命名与管理端 CallLogItemDTO 一致。
type clItemView struct {
	ID               int64     `json:"id"`
	ApiKeyID         int64     `json:"apiKeyId"`
	ApiKeyName       string    `json:"apiKeyName"`
	ApiKeyMasked     string    `json:"apiKeyMasked"`
	TraceID          string    `json:"traceId"`
	CreatedAt        time.Time `json:"createdAt"`
	EntryType        string    `json:"entryType"`
	BizID            string    `json:"bizId"`
	Source           string    `json:"source"`
	ClientIP         string    `json:"clientIp"`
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
	Cost             float64   `json:"cost"`
}

func clToItem(i *domain.CallLogItem) clItemView {
	masked := ""
	if i.ApiKeyValue != "" {
		masked = secret.Mask(i.ApiKeyValue, 5, 4)
	}
	return clItemView{
		ID: i.ID, ApiKeyID: i.ApiKeyID, ApiKeyName: i.ApiKeyName, ApiKeyMasked: masked, TraceID: i.TraceID, CreatedAt: i.CreatedAt,
		EntryType: i.EntryType, BizID: i.BizID, Source: i.Source, ClientIP: i.ClientIP, SceneID: i.SceneID, SceneCode: i.SceneCode,
		SceneVersionID: i.SceneVersionID, VersionNo: i.VersionNo, ModelID: i.ModelID, Status: i.Status,
		PromptTokens: i.PromptTokens, CompletionTokens: i.CompletionTokens, LatencyMs: i.LatencyMS,
		FallbackUsed: i.FallbackUsed, UsageEstimated: i.UsageEstimated, Stream: i.Stream, Cost: i.Cost,
	}
}

type clPrice struct {
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheHit   float64 `json:"cacheHit"`
	CacheWrite float64 `json:"cacheWrite"`
}

// clDetailView 日志详情输出；大文本字段经 clTruncateDetail 截断。
type clDetailView struct {
	clItemView
	TraceMatches       int                    `json:"traceMatches,omitempty"`
	CachedTokens       int32                  `json:"cachedTokens"`
	CacheWriteTokens   int32                  `json:"cacheWriteTokens"`
	Price              clPrice                `json:"price"`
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
	Truncated          bool                   `json:"truncated,omitempty"`
	TruncatedFields    []string               `json:"truncatedFields,omitempty"`
}

func clToDetail(d *domain.CallLogDetail) *clDetailView {
	return &clDetailView{
		clItemView: clToItem(&d.CallLogItem), CachedTokens: d.CachedTokens, CacheWriteTokens: d.CacheWriteTokens,
		Price:   clPrice{Input: d.Price.Input, Output: d.Price.Output, CacheHit: d.Price.CacheHit, CacheWrite: d.Price.CacheWrite},
		APIPath: d.APIPath, SceneName: d.SceneName, InputVars: d.InputVars, Images: d.Images, RenderedMessages: d.RenderedMessages,
		Response: d.Response, ClientRequest: d.ClientRequest, RawRequest: d.RawRequest, RawResponse: d.RawResponse,
		RawRequestPath: d.RawRequestPath, RawRequestHeaders: d.RawRequestHeaders,
		RawResponseStatus: d.RawResponseStatus, RawResponseHeaders: d.RawResponseHeaders, ErrorMsg: d.ErrorMsg,
	}
}

// clTruncateText 按字节上限截断，保证不切断 UTF-8 字符；未超限原样返回。
func clTruncateText(s string, limit int) (string, bool) {
	if len(s) <= limit {
		return s, false
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut], true
}

// clTruncateDetail 截断详情中超过 limit 字节的大文本字段，并设置 Truncated / TruncatedFields。
func clTruncateDetail(v *clDetailView, limit int) {
	fields := []struct {
		name string
		p    *string
	}{
		{"clientRequest", &v.ClientRequest}, {"rawRequest", &v.RawRequest},
		{"response", &v.Response}, {"rawResponse", &v.RawResponse}, {"errorMsg", &v.ErrorMsg},
	}
	for _, f := range fields {
		if s, cut := clTruncateText(*f.p, limit); cut {
			*f.p = s
			v.Truncated = true
			v.TruncatedFields = append(v.TruncatedFields, f.name)
		}
	}
}

func callLogTools(d Deps) []Tool {
	return []Tool{
		{
			Name: "call_log_search",
			Description: "检索当前工作空间的调用日志（只读，列表项不含请求/响应正文）。不传时间范围则查全部；显式给出 from 时，from~to 跨度最大 30 天。" +
				"pageSize 默认 20，最大 500。返回 total、page、pageSize 与 items。",
			InputSchema: obj(map[string]any{
				"from":      strProp("开始时间 RFC3339（含）"),
				"to":        strProp("结束时间 RFC3339（不含），默认当前时间"),
				"sceneCode": strProp("场景编码"),
				"versionId": intProp("场景版本 ID"),
				"modelId":   intProp("模型 ID（按工作空间隔离，属于目标空间）"),
				"apiKeyId":  intProp("虚拟密钥 ID"),
				"clientIp":  strProp("来源 IP（精确匹配）"),
				"status":    enumProp("调用状态", domain.CallSuccess, domain.CallFailed, domain.CallInterrupted),
				"entryType": enumProp("入口类型", domain.EntryInvoke, domain.EntryOpenAI),
				"source":    enumProp("调用来源", domain.SourceAPI, domain.SourcePlayground),
				"traceId":   strProp("traceId"),
				"bizId":     strProp("业务 ID"),
				"page":      intProp("页码，默认 1"),
				"pageSize":  intProp("每页条数，默认 20，最大 500"),
			}),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					From      string `json:"from"`
					To        string `json:"to"`
					SceneCode string `json:"sceneCode"`
					VersionID *int64 `json:"versionId"`
					ModelID   *int64 `json:"modelId"`
					ApiKeyID  *int64 `json:"apiKeyId"`
					ClientIP  string `json:"clientIp"`
					Status    string `json:"status"`
					EntryType string `json:"entryType"`
					Source    string `json:"source"`
					TraceID   string `json:"traceId"`
					BizID     string `json:"bizId"`
					Page      int    `json:"page"`
					PageSize  int    `json:"pageSize"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				from, err := clParseTime("from", a.From)
				if err != nil {
					return nil, err
				}
				to, err := clParseTime("to", a.To)
				if err != nil {
					return nil, err
				}
				f := port.CallLogFilter{
					From: from, To: to, SceneCode: a.SceneCode, VersionID: a.VersionID, ModelID: a.ModelID, ApiKeyID: a.ApiKeyID, ClientIP: strings.TrimSpace(a.ClientIP),
					Status: a.Status, EntryType: a.EntryType, Source: a.Source, TraceID: a.TraceID, BizID: a.BizID,
					Page: a.Page, PageSize: a.PageSize,
				}
				if f.Page < 1 {
					f.Page = 1
				}
				if f.PageSize < 1 {
					f.PageSize = 20
				} else if f.PageSize > 500 {
					f.PageSize = 500
				}
				items, total, err := d.CallLog.Search(ctx, f)
				if err != nil {
					return nil, err
				}
				out := make([]clItemView, 0, len(items))
				for i := range items {
					out = append(out, clToItem(&items[i]))
				}
				return map[string]any{"total": total, "page": f.Page, "pageSize": f.PageSize, "items": out}, nil
			},
		},
		{
			Name: "call_log_get",
			Description: "查看调用日志详情（只读），含输入变量、渲染后提示词、请求与响应。用 id（日志 ID）或 traceId（响应头 X-Trace-Id / 日志列表中的 traceId）二选一定位；" +
				"traceId 命中多条时返回最新一条，并在 traceMatches 中给出命中条数。请求/响应等大文本字段超过 32KB 会被截断，" +
				"此时结果含 truncated: true 与 truncatedFields（被截断字段名列表）。",
			InputSchema: obj(map[string]any{
				"id":      intProp("日志 ID（与 traceId 二选一）"),
				"traceId": strProp("请求链路 ID（与 id 二选一），精确匹配"),
			}),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					ID      int64  `json:"id"`
					TraceID string `json:"traceId"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				a.TraceID = strings.TrimSpace(a.TraceID)
				if (a.ID > 0) == (a.TraceID != "") {
					return nil, apperr.BadRequest("id 与 traceId 必须且只能提供一个")
				}
				matches := 0
				if a.TraceID != "" {
					items, total, err := d.CallLog.Search(ctx, port.CallLogFilter{TraceID: a.TraceID, Page: 1, PageSize: 1})
					if err != nil {
						return nil, err
					}
					if len(items) == 0 {
						return nil, apperr.NotFound("未找到该 traceId 的调用日志")
					}
					a.ID, matches = items[0].ID, int(total)
				}
				det, err := d.CallLog.Get(ctx, a.ID)
				if err != nil {
					return nil, err
				}
				v := clToDetail(det)
				clTruncateDetail(v, clMaxText)
				if matches > 1 {
					v.TraceMatches = matches
				}
				return v, nil
			},
		},
	}
}

func clParseTime(name, s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, apperr.BadRequest(name + " 需为 RFC3339 时间")
	}
	return t, nil
}
