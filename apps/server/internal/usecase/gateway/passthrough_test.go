package gateway

import (
	"context"
	"testing"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

// capProvider 记录发往上游的请求体。
type capProvider struct{ bodies *[]map[string]any }

func (capProvider) Headers(cred string) map[string]string { return map[string]string{} }
func (p capProvider) Invoke(_ context.Context, r *port.UpstreamRequest) (*port.UpstreamResponse, error) {
	*p.bodies = append(*p.bodies, r.Body)
	return &port.UpstreamResponse{Body: []byte(`{"ok":true}`)}, nil
}
func (p capProvider) InvokeStream(_ context.Context, r *port.UpstreamRequest) (port.UpstreamStream, error) {
	*p.bodies = append(*p.bodies, r.Body)
	return &fakeStream{events: [][]byte{[]byte("data: {}\n\n")}, failAt: -1}, nil
}

func TestBuildUpstreamRequestMergeOrder(t *testing.T) {
	extra := map[string]any{
		"tools": []any{"t"}, "temperature": 0.9, "max_tokens": 100,
		"model": "client-model", "messages": "client-msgs", "stream": true,
	}
	params := map[string]any{"temperature": 0.2, "model": "ignored", "top_p": 0.5}
	b := BuildUpstreamRequest(params, "upstream", []string{"m"}, extra, false)

	if b["model"] != "upstream" {
		t.Errorf("model 应为上游模型名: %v", b["model"])
	}
	if m, ok := b["messages"].([]string); !ok || len(m) != 1 {
		t.Errorf("messages 应由网关写入: %v", b["messages"])
	}
	if b["temperature"] != 0.2 {
		t.Errorf("同名字段应以场景参数为准: %v", b["temperature"])
	}
	if b["max_tokens"] != 100 || b["top_p"] != 0.5 {
		t.Errorf("其余字段应保留: %v", b)
	}
	if ts, _ := b["tools"].([]any); len(ts) != 1 {
		t.Errorf("tools 应透传: %v", b["tools"])
	}
	if _, ok := b["stream"]; ok {
		t.Errorf("非流式不应带 stream（客户端传的 stream 由网关控制）: %v", b["stream"])
	}
}

func TestBuildUpstreamRequestStreamOptions(t *testing.T) {
	extra := map[string]any{"stream_options": map[string]any{"include_usage": false, "foo": "bar"}}
	b := BuildUpstreamRequest(nil, "u", nil, extra, true)
	so := b["stream_options"].(map[string]any)
	if b["stream"] != true || so["include_usage"] != true || so["foo"] != "bar" {
		t.Fatalf("流式应强制 include_usage 并保留其余 stream_options: %v", b)
	}
	if extra["stream_options"].(map[string]any)["include_usage"] != false {
		t.Fatal("不应修改调用方传入的 map")
	}

	b = BuildUpstreamRequest(nil, "u", nil, extra, false)
	if _, ok := b["stream_options"]; ok {
		t.Fatalf("非流式不应带 stream_options: %v", b)
	}
}

func TestBuildUpstreamBodyCompat(t *testing.T) {
	b := BuildUpstreamBody(map[string]any{"temperature": 0.1}, "m", []domain.PromptMessage{{Role: "user", Content: "x"}}, true)
	if b["model"] != "m" || b["temperature"] != 0.1 || b["stream"] != true {
		t.Fatalf("评测回放用的旧签名行为应不变: %v", b)
	}
}

func TestExecutePassthroughRawMessages(t *testing.T) {
	var bodies []map[string]any
	svc := newSvc(runtimeWith(false, 0), capProvider{&bodies}, &recSink{})
	raw := []map[string]any{
		{"role": "user", "content": "hi"},
		{"role": "assistant", "content": nil, "tool_calls": []any{map[string]any{"id": "c1"}}},
		{"role": "tool", "tool_call_id": "c1", "content": "ok"},
	}
	in := Input{
		Key: key, SceneCode: "s", EntryType: domain.EntryOpenAI,
		Messages:    []domain.PromptMessage{{Role: "user", Content: "hi"}},
		RawMessages: raw,
		Extra:       map[string]any{"tools": []any{"t"}, "temperature": 0.9},
	}
	if err := svc.Execute(context.Background(), in, &fakeSink{}); err != nil {
		t.Fatal(err)
	}
	b := bodies[0]
	msgs, ok := b["messages"].([]map[string]any)
	if !ok || len(msgs) != 3 || msgs[2]["tool_call_id"] != "c1" || msgs[1]["tool_calls"] == nil {
		t.Fatalf("应原样发送含工具调用的完整消息: %#v", b["messages"])
	}
	if ts, _ := b["tools"].([]any); len(ts) != 1 {
		t.Fatalf("tools 应透传: %v", b)
	}
	if b["temperature"] != 0.2 || b["model"] != "primary" {
		t.Fatalf("模型配置应以场景为准: temperature=%v model=%v", b["temperature"], b["model"])
	}
}

func TestExecuteTailMessagesAfterTemplate(t *testing.T) {
	var bodies []map[string]any
	svc := newSvc(runtimeWith(false, 0), capProvider{&bodies}, &recSink{})
	in := Input{
		Key: key, SceneCode: "s", EntryType: domain.EntryOpenAI,
		Variables: map[string]any{"text": "世界"},
		TailMessages: []map[string]any{
			{"role": "assistant", "content": nil, "tool_calls": []any{map[string]any{"id": "c1"}}},
			{"role": "tool", "tool_call_id": "c1", "content": "ok"},
		},
	}
	if err := svc.Execute(context.Background(), in, &fakeSink{}); err != nil {
		t.Fatal(err)
	}
	msgs, ok := bodies[0]["messages"].([]any)
	if !ok || len(msgs) != 3 {
		t.Fatalf("应为模板消息 + 续接消息: %#v", bodies[0]["messages"])
	}
	first, ok := msgs[0].(domain.PromptMessage)
	if !ok || first.Content != "hi 世界" {
		t.Fatalf("首条应为渲染后的模板消息: %#v", msgs[0])
	}
	if last, _ := msgs[2].(map[string]any); last["role"] != "tool" {
		t.Fatalf("续接消息应在模板之后: %#v", msgs[2])
	}
}

func TestExecuteNoExtraKeepsLegacyMessages(t *testing.T) {
	var bodies []map[string]any
	svc := newSvc(runtimeWith(false, 0), capProvider{&bodies}, &recSink{})
	in := Input{Key: key, SceneCode: "s", EntryType: domain.EntryOpenAI, Variables: map[string]any{"text": "x"}}
	if err := svc.Execute(context.Background(), in, &fakeSink{}); err != nil {
		t.Fatal(err)
	}
	if msgs, ok := bodies[0]["messages"].([]domain.PromptMessage); !ok || len(msgs) != 1 || msgs[0].Content != "hi x" {
		t.Fatalf("无透传输入时行为应与原来一致: %#v", bodies[0]["messages"])
	}
}

func TestExecuteStreamKeepsClientStreamOptions(t *testing.T) {
	var bodies []map[string]any
	svc := newSvc(runtimeWith(false, 0), capProvider{&bodies}, &recSink{})
	in := Input{
		Key: key, SceneCode: "s", EntryType: domain.EntryOpenAI, Stream: true,
		Variables: map[string]any{"text": "x"},
		Extra:     map[string]any{"stream_options": map[string]any{"foo": "bar"}},
	}
	if err := svc.Execute(context.Background(), in, &fakeSink{}); err != nil {
		t.Fatal(err)
	}
	so := bodies[0]["stream_options"].(map[string]any)
	if so["include_usage"] != true || so["foo"] != "bar" {
		t.Fatalf("stream_options=%v", so)
	}
}
