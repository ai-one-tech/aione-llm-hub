package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/admin"
	"aione-llm-hub/server/internal/usecase/port"
)

type clRepo struct {
	port.CallLogRepository
	detail *domain.CallLogDetail
	last   port.CallLogFilter
}

func (r *clRepo) Search(_ context.Context, f port.CallLogFilter) ([]domain.CallLogItem, int64, error) {
	r.last = f
	switch f.TraceID {
	case "tr_ok":
		return []domain.CallLogItem{{ID: 5}}, 1, nil
	case "tr_multi":
		return []domain.CallLogItem{{ID: 5}}, 3, nil
	case "tr_none":
		return nil, 0, nil
	}
	return []domain.CallLogItem{{ID: 1, ApiKeyValue: "gw_abcdef0123456789abcdef", SceneCode: "s1"}}, 1, nil
}

func (r *clRepo) Get(_ context.Context, ws, id int64) (*domain.CallLogDetail, error) {
	if r.detail == nil || id != r.detail.ID {
		return nil, domain.ErrNotFound
	}
	return r.detail, nil
}

func clTool(t *testing.T, tools []Tool, name string) Tool {
	t.Helper()
	for _, tl := range tools {
		if tl.Name == name {
			return tl
		}
	}
	t.Fatalf("工具不存在: %s", name)
	return Tool{}
}

func TestCallLogClTruncateDetail(t *testing.T) {
	v := &clDetailView{Response: strings.Repeat("a", 100), RawResponse: strings.Repeat("好", 100), ClientRequest: "small"}
	clTruncateDetail(v, 50)
	if !v.Truncated || len(v.TruncatedFields) != 2 || v.TruncatedFields[0] != "response" || v.TruncatedFields[1] != "rawResponse" {
		t.Fatalf("标记: %+v", v.TruncatedFields)
	}
	if len(v.Response) != 50 || len(v.RawResponse) > 50 || !strings.HasPrefix(strings.Repeat("好", 100), v.RawResponse) {
		t.Fatalf("截断结果: %d %d", len(v.Response), len(v.RawResponse))
	}
	if v.ClientRequest != "small" {
		t.Fatal("未超限应原样")
	}
	w := &clDetailView{Response: "ok"}
	clTruncateDetail(w, 50)
	if w.Truncated || w.TruncatedFields != nil {
		t.Fatal("未超限不应标记")
	}
	b, _ := json.Marshal(w)
	if strings.Contains(string(b), "truncated") {
		t.Fatalf("未截断不应输出标记: %s", b)
	}
}

func TestCallLogClSearchSpanTooLong(t *testing.T) {
	d := Deps{CallLog: admin.NewCallLogUsecase(&clRepo{})}
	ctx := reqctx.WithWorkspace(context.Background(), 1)
	tl := clTool(t, callLogTools(d), "call_log_search")
	_, err := tl.Handler(ctx, &admin.McpPrincipal{}, json.RawMessage(`{"from":"2026-01-01T00:00:00Z","to":"2026-03-01T00:00:00Z"}`))
	if err == nil || apperr.As(err).Status != 400 || !strings.Contains(err.Error(), "30 天") {
		t.Fatalf("期望跨度错误: %v", err)
	}
	// 经 server 调用应为 isError 结果
	s := NewServer([]Tool{tl})
	resp := s.Handle(ctx, &admin.McpPrincipal{}, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"call_log_search","arguments":{"from":"2026-01-01T00:00:00Z","to":"2026-03-01T00:00:00Z"}}}`))
	b, _ := json.Marshal(resp)
	if !strings.Contains(string(b), `"isError":true`) {
		t.Fatalf("应为 isError: %s", b)
	}
}

func TestCallLogClSearchDefaultsAndMasking(t *testing.T) {
	repo := &clRepo{}
	d := Deps{CallLog: admin.NewCallLogUsecase(repo)}
	ctx := reqctx.WithWorkspace(context.Background(), 7)
	tl := clTool(t, callLogTools(d), "call_log_search")
	out, err := tl.Handler(ctx, &admin.McpPrincipal{}, json.RawMessage(`{"sceneCode":"s1","modelId":3}`))
	if err != nil {
		t.Fatal(err)
	}
	if repo.last.PageSize != 20 || repo.last.WorkspaceID != 7 || repo.last.ModelID == nil || *repo.last.ModelID != 3 {
		t.Fatalf("filter: %+v", repo.last)
	}
	b, _ := json.Marshal(out)
	s := string(b)
	if strings.Contains(s, "abcdef0123456789abcdef") || !strings.Contains(s, `"apiKeyMasked":"gw_ab****cdef"`) || !strings.Contains(s, `"total":1`) {
		t.Fatalf("输出: %s", s)
	}
	_, err = tl.Handler(ctx, &admin.McpPrincipal{}, json.RawMessage(`{"from":"not-a-time"}`))
	if apperr.As(err).Status != 400 {
		t.Fatalf("期望 400: %v", err)
	}
	_, err = tl.Handler(ctx, &admin.McpPrincipal{}, json.RawMessage(`{"page":"x"}`))
	if apperr.As(err).Status != 400 {
		t.Fatalf("期望 400: %v", err)
	}
}

func TestCallLogClGetTruncatesAndNotFound(t *testing.T) {
	big := strings.Repeat("x", clMaxText+10)
	repo := &clRepo{detail: &domain.CallLogDetail{
		CallLogItem: domain.CallLogItem{ID: 5, ApiKeyValue: "gw_abcdef0123456789abcdef", CreatedAt: time.Now()},
		RawRequest:  big, Response: "short",
	}}
	d := Deps{CallLog: admin.NewCallLogUsecase(repo)}
	ctx := reqctx.WithWorkspace(context.Background(), 1)
	tl := clTool(t, callLogTools(d), "call_log_get")
	out, err := tl.Handler(ctx, &admin.McpPrincipal{}, json.RawMessage(`{"id":5}`))
	if err != nil {
		t.Fatal(err)
	}
	v := out.(*clDetailView)
	if !v.Truncated || len(v.RawRequest) != clMaxText || v.Response != "short" {
		t.Fatalf("detail: truncated=%v len=%d", v.Truncated, len(v.RawRequest))
	}
	if _, err := tl.Handler(ctx, &admin.McpPrincipal{}, json.RawMessage(`{"id":9}`)); apperr.As(err).Status != 404 {
		t.Fatalf("期望 404: %v", err)
	}
}

func TestCallLogClGetByTraceID(t *testing.T) {
	repo := &clRepo{detail: &domain.CallLogDetail{
		CallLogItem: domain.CallLogItem{ID: 5, TraceID: "tr_ok", CreatedAt: time.Now()}, Response: "resp",
	}}
	tl := clTool(t, callLogTools(Deps{CallLog: admin.NewCallLogUsecase(repo)}), "call_log_get")
	ctx := reqctx.WithWorkspace(context.Background(), 1)
	call := func(body string) (any, error) { return tl.Handler(ctx, &admin.McpPrincipal{}, json.RawMessage(body)) }

	out, err := call(`{"traceId":" tr_ok "}`) // 前后空白被忽略
	if err != nil {
		t.Fatal(err)
	}
	v := out.(*clDetailView)
	if v.ID != 5 || v.Response != "resp" || v.TraceMatches != 0 || repo.last.TraceID != "tr_ok" {
		t.Fatalf("traceId 单条命中: %+v last=%+v", v, repo.last)
	}
	out, err = call(`{"traceId":"tr_multi"}`)
	if err != nil || out.(*clDetailView).TraceMatches != 3 {
		t.Fatalf("多条命中应标注 traceMatches: %v %v", out, err)
	}
	if _, err = call(`{"traceId":"tr_none"}`); apperr.As(err).Status != 404 {
		t.Fatalf("未命中应 404: %v", err)
	}
	for _, bad := range []string{`{}`, `{"id":5,"traceId":"tr_ok"}`, `{"traceId":"  "}`} {
		if _, err = call(bad); apperr.As(err).Status != 400 {
			t.Fatalf("%s 应 400: %v", bad, err)
		}
	}
	if out, err = call(`{"id":5}`); err != nil || out.(*clDetailView).ID != 5 { // 原有按 id 用法不变
		t.Fatalf("按 id: %v %v", out, err)
	}
}
