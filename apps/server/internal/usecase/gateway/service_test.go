package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/port"
)

// ---- 测试替身 ----

type fakeLoader struct{ rt *domain.SceneRuntime }

func (f fakeLoader) LoadVersion(ctx context.Context, ws int64, _ string, _ int32) (*domain.SceneRuntime, error) {
	return f.Load(ctx, ws, "")
}

func (f fakeLoader) Load(context.Context, int64, string) (*domain.SceneRuntime, error) {
	if f.rt == nil {
		return nil, domain.ErrNotFound
	}
	return f.rt, nil
}

type fakeStream struct {
	events [][]byte
	failAt int // >=0：读到第几个事件时失败（0 表示首个事件就失败）
	i      int
}

func (s *fakeStream) Recv() ([]byte, error) {
	if s.failAt >= 0 && s.i == s.failAt {
		return nil, &port.UpstreamError{Err: errors.New("boom")}
	}
	if s.i >= len(s.events) {
		return nil, io.EOF
	}
	s.i++
	return s.events[s.i-1], nil
}
func (s *fakeStream) Usage() *port.Usage { return nil }
func (s *fakeStream) Content() string    { return "abc" }
func (s *fakeStream) Close() error       { return nil }

type fakeProvider struct {
	calls   *[]string
	fail    bool
	stream  *fakeStream
	usage   *port.Usage
	content string
}

func (p fakeProvider) Headers(cred string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + cred, "Content-Type": "application/json"}
}

func (p fakeProvider) Invoke(_ context.Context, r *port.UpstreamRequest) (*port.UpstreamResponse, error) {
	*p.calls = append(*p.calls, r.Body["model"].(string))
	if p.fail {
		return nil, &port.UpstreamError{Status: 500}
	}
	return &port.UpstreamResponse{Body: []byte(`{"ok":true}`), Content: p.content, Usage: p.usage}, nil
}
func (p fakeProvider) InvokeStream(_ context.Context, r *port.UpstreamRequest) (port.UpstreamStream, error) {
	*p.calls = append(*p.calls, r.Body["model"].(string))
	if p.fail {
		return nil, &port.UpstreamError{Status: 500}
	}
	return p.stream, nil
}

type fakeFactory struct{ byType map[string]port.Provider }

func (f fakeFactory) For(t string) (port.Provider, error) { return f.byType[t], nil }

type fakeSink struct {
	headers map[string]string
	json    []byte
	events  [][]byte
	started bool
}

func (s *fakeSink) SetHeader(k, v string) {
	if s.headers == nil {
		s.headers = map[string]string{}
	}
	s.headers[k] = v
}
func (s *fakeSink) WriteJSON(_ int, b []byte) error { s.json, s.started = b, true; return nil }
func (s *fakeSink) BeginStream() error              { s.started = true; return nil }
func (s *fakeSink) WriteEvent(e []byte) error       { s.events = append(s.events, e); return nil }

type recSink struct{ evs []*domain.CallEvent }

func (r *recSink) Record(e *domain.CallEvent) { r.evs = append(r.evs, e) }

func runtimeWith(fallback bool, retry int32) *domain.SceneRuntime {
	rt := &domain.SceneRuntime{
		Scene: domain.Scene{ID: 1, Code: "s"},
		Version: domain.SceneVersion{
			ID: 9, VersionNo: 2, TimeoutMS: 1000, RetryTimes: retry,
			Messages:  []domain.PromptMessage{{Role: "user", Content: "hi {{text}}"}},
			Variables: []domain.VariableDef{{Name: "text", Required: true}},
			Params:    map[string]any{"temperature": 0.2, "model": "ignored"},
		},
		Primary: domain.ResolvedModel{Model: domain.Model{ID: 1, ModelID: "primary"}, Provider: domain.Provider{Type: "t"}},
	}
	if fallback {
		rt.Fallback = &domain.ResolvedModel{Model: domain.Model{ID: 2, ModelID: "fallback"}, Provider: domain.Provider{Type: "t"}}
	}
	return rt
}

func newSvc(rt *domain.SceneRuntime, prov port.Provider, rec *recSink) *Service {
	return NewService(NewAuthenticator(nil, nil), fakeLoader{rt}, nil, fakeFactory{map[string]port.Provider{"t": prov}}, rec)
}

var key = &domain.ApiKey{ID: 5, WorkspaceID: 7, Status: domain.StatusActive}

func in(vars map[string]any, stream bool) Input {
	return Input{Key: key, SceneCode: "s", Variables: vars, Stream: stream, EntryType: domain.EntryInvoke}
}

// ---- 用例 ----

func TestExecuteSuccessNonStream(t *testing.T) {
	var calls []string
	rec := &recSink{}
	sink := &fakeSink{}
	svc := newSvc(runtimeWith(false, 0), fakeProvider{calls: &calls, content: "hello"}, rec)
	if err := svc.Execute(context.Background(), in(map[string]any{"text": "x"}, false), sink); err != nil {
		t.Fatal(err)
	}
	ev := rec.evs[0]
	// 响应体保留上游原始字段，网关只额外追加 trace_id（与响应头、调用日志一致）
	var body map[string]any
	if err := json.Unmarshal(sink.json, &body); err != nil {
		t.Fatalf("响应体不是合法 JSON: %s", sink.json)
	}
	if body["ok"] != true || body["trace_id"] != ev.TraceID || sink.headers["X-Trace-Id"] != ev.TraceID || ev.Status != domain.CallSuccess {
		t.Fatalf("json=%s ev=%+v", sink.json, ev)
	}
	if ev.RenderedMessages[0].Content != "hi x" || !ev.UsageEstimated || ev.CompletionTokens == 0 {
		t.Fatalf("渲染或估算不符: %+v", ev)
	}
}

func TestExecuteDebugNonStream(t *testing.T) {
	var calls []string
	rt := runtimeWith(false, 0)
	rt.Primary.Provider.Credential = "sk-abcdefghijklmnopqrstuvwxyz"
	svc := newSvc(rt, fakeProvider{calls: &calls}, &recSink{})
	sink := &fakeSink{}
	i := in(map[string]any{"text": "x"}, false)
	i.Debug = true
	if err := svc.Execute(context.Background(), i, sink); err != nil {
		t.Fatal(err)
	}
	var out struct {
		OK    bool `json:"ok"`
		Debug struct {
			Upstream struct {
				Headers map[string]string `json:"headers"`
				Body    map[string]any    `json:"body"`
			} `json:"upstream"`
		} `json:"debug"`
	}
	if err := json.Unmarshal(sink.json, &out); err != nil {
		t.Fatal(err)
	}
	b := out.Debug.Upstream.Body
	if !out.OK || b["model"] != "primary" || b["temperature"] != 0.2 || b["messages"] == nil {
		t.Fatalf("debug 内容不符: %s", sink.json)
	}
	h := out.Debug.Upstream.Headers
	if h["Authorization"] != "Bearer sk-abc****wxyz" || h["Content-Type"] != "application/json" {
		t.Fatalf("headers 不符: %v", h)
	}
	if strings.Contains(string(sink.json), "sk-abcdefghijklmnopqrstuvwxyz") {
		t.Fatal("debug 不应包含凭证明文")
	}
}

func TestMaskSecret(t *testing.T) {
	cases := map[string]string{
		"Bearer sk-abcdefghijklmnopqrstuvwxyz": "Bearer sk-abc****wxyz",
		"sk-abcdefghijklmnopqrstuvwxyz":        "sk-abc****wxyz",
		"Bearer short":                         "Bearer ****",
		"":                                     "****",
	}
	for in, want := range cases {
		if got := maskSecret(in); got != want {
			t.Errorf("maskSecret(%q)=%q 期望 %q", in, got, want)
		}
	}
}

func TestExecuteNoDebugByDefault(t *testing.T) {
	var calls []string
	svc := newSvc(runtimeWith(false, 0), fakeProvider{calls: &calls}, &recSink{})
	sink := &fakeSink{}
	if err := svc.Execute(context.Background(), in(map[string]any{"text": "x"}, false), sink); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(sink.json), "debug") {
		t.Fatalf("未开启 debug 不应返回: %s", sink.json)
	}
}

func TestExecuteMissingVariableStillCallsUpstream(t *testing.T) {
	var calls []string
	rec := &recSink{}
	svc := newSvc(runtimeWith(false, 0), fakeProvider{calls: &calls}, rec)
	if err := svc.Execute(context.Background(), in(map[string]any{}, false), &fakeSink{}); err != nil {
		t.Fatalf("缺变量应允许调用: %v", err)
	}
	if len(calls) != 1 || len(rec.evs) != 1 || rec.evs[0].Status != domain.CallSuccess {
		t.Fatalf("calls=%v evs=%v", calls, rec.evs)
	}
}

func TestExecuteRawMessagesSkipTemplate(t *testing.T) {
	var calls []string
	rec := &recSink{}
	svc := newSvc(runtimeWith(false, 0), fakeProvider{calls: &calls}, rec)
	input := in(nil, false)
	input.Messages = []domain.PromptMessage{{Role: "user", Content: "hello {{x}}"}}
	if err := svc.Execute(context.Background(), input, &fakeSink{}); err != nil {
		t.Fatal(err)
	}
	if got := rec.evs[0].RenderedMessages; len(got) != 1 || got[0].Content != "hello {{x}}" {
		t.Fatalf("原样消息不应被渲染: %v", got)
	}
}

func TestExecuteSceneNotFoundAndForbidden(t *testing.T) {
	var calls []string
	if err := newSvc(nil, fakeProvider{calls: &calls}, &recSink{}).Execute(context.Background(), in(nil, false), &fakeSink{}); apperr.As(err).Status != 404 {
		t.Fatalf("err=%v", err)
	}
	k := &domain.ApiKey{WorkspaceID: 7, SceneWhitelist: []string{"other"}}
	err := newSvc(runtimeWith(false, 0), fakeProvider{calls: &calls}, &recSink{}).Execute(context.Background(), Input{Key: k, SceneCode: "s"}, &fakeSink{})
	if apperr.As(err).Status != 403 {
		t.Fatalf("err=%v", err)
	}
}

func TestExecuteFallbackOnPrimaryFailure(t *testing.T) {
	var calls []string
	rec := &recSink{}
	// 主、降级同一 Provider 类型：按调用次数区分——主模型失败，降级成功
	prov := &switchProvider{calls: &calls, failModel: "primary"}
	svc := newSvc(runtimeWith(true, 1), prov, rec)
	if err := svc.Execute(context.Background(), in(map[string]any{"text": "x"}, false), &fakeSink{}); err != nil {
		t.Fatal(err)
	}
	// 主模型 1 次 + 重试 1 次，然后降级
	if len(calls) != 3 || calls[0] != "primary" || calls[1] != "primary" || calls[2] != "fallback" {
		t.Fatalf("calls=%v", calls)
	}
	if !rec.evs[0].FallbackUsed || rec.evs[0].ModelID != 2 {
		t.Fatalf("ev=%+v", rec.evs[0])
	}
}

type switchProvider struct {
	calls     *[]string
	failModel string
}

func (p *switchProvider) Headers(string) map[string]string { return map[string]string{} }

func (p *switchProvider) Invoke(_ context.Context, r *port.UpstreamRequest) (*port.UpstreamResponse, error) {
	m := r.Body["model"].(string)
	*p.calls = append(*p.calls, m)
	if m == p.failModel {
		return nil, &port.UpstreamError{Status: 503}
	}
	return &port.UpstreamResponse{Body: []byte(`{}`), Content: "ok", Usage: &port.Usage{PromptTokens: 1, CompletionTokens: 1, TotalTokens: 2}}, nil
}
func (p *switchProvider) InvokeStream(ctx context.Context, r *port.UpstreamRequest) (port.UpstreamStream, error) {
	return nil, errors.New("unused")
}

func TestStreamFailureBeforeFirstEventFallsBack(t *testing.T) {
	var calls []string
	sp := &streamSwitch{calls: &calls}
	svc := newSvc(runtimeWith(true, 0), sp, &recSink{})
	sink := &fakeSink{}
	if err := svc.Execute(context.Background(), in(map[string]any{"text": "x"}, true), sink); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || len(sink.events) != 2 {
		t.Fatalf("calls=%v events=%d", calls, len(sink.events))
	}
}

type streamSwitch struct{ calls *[]string }

func (p *streamSwitch) Headers(string) map[string]string { return map[string]string{} }

func (p *streamSwitch) Invoke(context.Context, *port.UpstreamRequest) (*port.UpstreamResponse, error) {
	return nil, errors.New("unused")
}
func (p *streamSwitch) InvokeStream(_ context.Context, r *port.UpstreamRequest) (port.UpstreamStream, error) {
	m := r.Body["model"].(string)
	*p.calls = append(*p.calls, m)
	if m == "primary" {
		return &fakeStream{failAt: 0}, nil // 首个事件前失败
	}
	return &fakeStream{events: [][]byte{[]byte("data: 1\n\n"), []byte("data: [DONE]\n\n")}, failAt: -1}, nil
}

func TestStreamFailureAfterStartNoFallback(t *testing.T) {
	var calls []string
	rec := &recSink{}
	prov := fakeProvider{calls: &calls, stream: &fakeStream{events: [][]byte{[]byte("data: 1\n\n"), []byte("data: 2\n\n")}, failAt: 1}}
	svc := newSvc(runtimeWith(true, 2), prov, rec)
	sink := &fakeSink{}
	err := svc.Execute(context.Background(), in(map[string]any{"text": "x"}, true), sink)
	if err == nil || len(calls) != 1 {
		t.Fatalf("流已开始后不应重试/降级: err=%v calls=%v", err, calls)
	}
	if rec.evs[0].Status != domain.CallFailed || rec.evs[0].FallbackUsed {
		t.Fatalf("ev=%+v", rec.evs[0])
	}
	// 1 个正常事件 + 1 个错误通知事件
	if len(sink.events) != 2 {
		t.Fatalf("events=%d", len(sink.events))
	}
}

func TestClientCancelMarksInterrupted(t *testing.T) {
	var calls []string
	rec := &recSink{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	svc := newSvc(runtimeWith(false, 0), fakeProvider{calls: &calls}, rec)
	_ = svc.Execute(ctx, in(map[string]any{"text": "x"}, false), &fakeSink{})
	if len(rec.evs) != 1 || rec.evs[0].Status != domain.CallInterrupted || len(calls) != 0 {
		t.Fatalf("evs=%v calls=%v", rec.evs, calls)
	}
}

func TestEstimateTokens(t *testing.T) {
	if EstimateTokens("abcdefgh") != 2 || EstimateTokens("你好") != 2 || EstimateTokens("") != 0 {
		t.Fatal("估算不符")
	}
}

func TestSourceOf(t *testing.T) {
	cases := map[string]string{"": domain.SourceAPI, "playground": domain.SourcePlayground, "PLAYGROUND": domain.SourceAPI, "x": domain.SourceAPI}
	for in, want := range cases {
		if got := sourceOf(in); got != want {
			t.Errorf("sourceOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestExecuteRecordsSource(t *testing.T) {
	for _, tc := range []struct{ in, want string }{{"playground", domain.SourcePlayground}, {"", domain.SourceAPI}, {"other", domain.SourceAPI}} {
		var calls []string
		rec := &recSink{}
		svc := newSvc(runtimeWith(false, 0), fakeProvider{calls: &calls, content: "hello"}, rec)
		input := in(map[string]any{"q": "hi"}, false)
		input.Source = tc.in
		if err := svc.Execute(context.Background(), input, &fakeSink{}); err != nil {
			t.Fatal(err)
		}
		if len(rec.evs) != 1 || rec.evs[0].Source != tc.want {
			t.Fatalf("source=%q 期望记为 %q: %+v", tc.in, tc.want, rec.evs)
		}
	}
}

func TestDescribeScene(t *testing.T) {
	def := "北京"
	rt := runtimeWith(false, 0)
	rt.Scene.Code, rt.Scene.Name, rt.Scene.Description = "greet", "问候场景", "向用户打招呼"
	rt.Version.Variables = []domain.VariableDef{{Name: "name", Required: true, Description: "姓名"}, {Name: "city", Default: &def}}
	svc := newSvc(rt, fakeProvider{calls: &[]string{}}, &recSink{})

	t.Run("有变量", func(t *testing.T) {
		info, err := svc.DescribeScene(context.Background(), &domain.ApiKey{WorkspaceID: 1}, "greet")
		if err != nil {
			t.Fatal(err)
		}
		if info.Description != "问候场景 - 向用户打招呼" || len(info.Variables) != 2 || !info.Variables[0].Required || *info.Variables[1].Default != "北京" {
			t.Fatalf("变量信息不符: %+v", info)
		}
	})
	t.Run("无变量返回空数组", func(t *testing.T) {
		rt2 := runtimeWith(false, 0)
		rt2.Version.Variables = nil
		info, err := newSvc(rt2, fakeProvider{calls: &[]string{}}, &recSink{}).DescribeScene(context.Background(), &domain.ApiKey{WorkspaceID: 1}, "greet")
		if err != nil || info.Variables == nil || len(info.Variables) != 0 {
			t.Fatalf("应为空数组而非 nil: %+v %v", info, err)
		}
	})
	t.Run("白名单外 404", func(t *testing.T) {
		_, err := svc.DescribeScene(context.Background(), &domain.ApiKey{WorkspaceID: 1, SceneWhitelist: []string{"other"}}, "greet")
		if apperr.As(err).Status != 404 {
			t.Fatalf("期望 404: %v", err)
		}
	})
	t.Run("无生效版本 404", func(t *testing.T) {
		_, err := newSvc(nil, fakeProvider{calls: &[]string{}}, &recSink{}).DescribeScene(context.Background(), &domain.ApiKey{WorkspaceID: 1}, "greet")
		if apperr.As(err).Status != 404 {
			t.Fatalf("期望 404: %v", err)
		}
	})
}

// pinLoader 区分生效版本与指定版本，记录被请求的版本号。
type pinLoader struct {
	active, pinned *domain.SceneRuntime
	gotNo          int32
}

func (p *pinLoader) Load(context.Context, int64, string) (*domain.SceneRuntime, error) {
	return p.active, nil
}
func (p *pinLoader) LoadVersion(_ context.Context, _ int64, _ string, no int32) (*domain.SceneRuntime, error) {
	p.gotNo = no
	if no != 3 {
		return nil, domain.ErrNotFound
	}
	return p.pinned, nil
}

func TestExecuteSceneVersionRef(t *testing.T) {
	active, pinned := runtimeWith(false, 0), runtimeWith(false, 0)
	pinned.Version.ID, pinned.Version.VersionNo = 11, 3
	pinned.Version.Messages = []domain.PromptMessage{{Role: "user", Content: "v3 {{text}}"}}
	var calls []string
	run := func(model string, k *domain.ApiKey) (*recSink, error) {
		rec := &recSink{}
		svc := NewService(NewAuthenticator(nil, nil), &pinLoader{active: active, pinned: pinned}, nil, fakeFactory{map[string]port.Provider{"t": fakeProvider{calls: &calls, content: "ok"}}}, rec)
		return rec, svc.Execute(context.Background(), Input{Key: k, SceneCode: model, Variables: map[string]any{"text": "x"}, EntryType: domain.EntryOpenAI}, &fakeSink{})
	}

	rec, err := run("s@v3", key)
	if err != nil || rec.evs[0].VersionNo != 3 || rec.evs[0].SceneCode != "s" || rec.evs[0].RenderedMessages[0].Content != "v3 x" {
		t.Fatalf("指定版本: err=%v ev=%+v", err, rec.evs)
	}
	if rec, err = run("s", key); err != nil || rec.evs[0].VersionNo != 2 {
		t.Fatalf("生效版本: err=%v", err)
	}
	if _, err = run("s@v9", key); apperr.As(err).Status != 404 {
		t.Fatalf("不存在的版本: err=%v", err)
	}
	if _, err = run("s@x", key); apperr.As(err).Status != 400 {
		t.Fatalf("格式错误: err=%v", err)
	}
	// 白名单按 sceneCode 判断，版本后缀不影响
	if _, err = run("s@v3", &domain.ApiKey{WorkspaceID: 7, SceneWhitelist: []string{"s"}}); err != nil {
		t.Fatalf("白名单: err=%v", err)
	}
	if _, err = run("s@v3", &domain.ApiKey{WorkspaceID: 7, SceneWhitelist: []string{"other"}}); apperr.As(err).Status != 403 {
		t.Fatalf("白名单拒绝: err=%v", err)
	}
}

func TestDescribeSceneVersionRef(t *testing.T) {
	pinned := runtimeWith(false, 0)
	pinned.Version.Variables = []domain.VariableDef{{Name: "only_v3"}}
	svc := NewService(NewAuthenticator(nil, nil), &pinLoader{active: runtimeWith(false, 0), pinned: pinned}, nil, nil, nil)
	info, err := svc.DescribeScene(context.Background(), key, "s@v3")
	if err != nil || info.Code != "s@v3" || info.Variables[0].Name != "only_v3" {
		t.Fatalf("info=%+v err=%v", info, err)
	}
	if _, err = svc.DescribeScene(context.Background(), key, "s@v8"); apperr.As(err).Status != 404 {
		t.Fatalf("err=%v", err)
	}
}
