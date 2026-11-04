package gateway

import (
	"context"
	"encoding/json"
	"testing"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

// embProvider 记录 embeddings 请求体并返回固定响应。
type embProvider struct{ bodies *[]map[string]any }

func (embProvider) Headers(string) map[string]string { return map[string]string{} }
func (embProvider) Invoke(context.Context, *port.UpstreamRequest) (*port.UpstreamResponse, error) {
	return nil, nil
}
func (embProvider) InvokeStream(context.Context, *port.UpstreamRequest) (port.UpstreamStream, error) {
	return nil, nil
}
func (embProvider) EmbeddingsURL(b string) string { return b + "/embeddings" }
func (p embProvider) Embed(_ context.Context, r *port.UpstreamRequest) (*port.UpstreamResponse, error) {
	*p.bodies = append(*p.bodies, r.Body)
	return &port.UpstreamResponse{Body: []byte(`{"data":[{"embedding":[0.1]}]}`), Usage: &port.Usage{PromptTokens: 3, TotalTokens: 3}}, nil
}

func embRuntime() *domain.SceneRuntime {
	rt := runtimeWith(false, 0)
	rt.Scene.TaskType = domain.SceneTaskEmbedding
	return rt
}

func TestEmbeddingsPassthrough(t *testing.T) {
	var bodies []map[string]any
	rec := &recSink{}
	sink := &fakeSink{}
	svc := newSvc(embRuntime(), embProvider{&bodies}, rec)
	body := map[string]any{"model": "s", "input": "你好", "dimensions": 256, "encoding_format": "float"}
	err := svc.Embeddings(context.Background(), EmbeddingInput{Key: key, SceneCode: "s", Body: body, APIPath: "/v1/embeddings", ClientBody: `{"model":"s"}`}, sink)
	if err != nil {
		t.Fatal(err)
	}
	b := bodies[0]
	if b["model"] != "primary" || b["dimensions"] != 256 || b["encoding_format"] != "float" || b["input"] != "你好" {
		t.Fatalf("应只替换 model、其余原样透传: %v", b)
	}
	if _, ok := b["temperature"]; ok {
		t.Fatalf("不应合并场景调用参数: %v", b)
	}
	if body["model"] != "s" {
		t.Fatal("不应修改调用方传入的 map")
	}
	if string(sink.json) != `{"data":[{"embedding":[0.1]}]}` {
		t.Fatalf("响应应原样返回: %s", sink.json)
	}
	ev := rec.evs[0]
	var cr map[string]any
	if ev.Status != domain.CallSuccess || ev.PromptTokens != 3 || ev.UsageEstimated || ev.RenderedMessages[0].Content != "你好" ||
		ev.RawRequest == "" || ev.RawRequestPath != "/embeddings" || json.Unmarshal([]byte(ev.ClientRequest), &cr) != nil || ev.RawResponse != "" {
		t.Fatalf("日志不符: %+v", ev)
	}
}

func TestEmbeddingsUnsupportedProvider(t *testing.T) {
	var calls []string
	rec := &recSink{}
	svc := newSvc(embRuntime(), fakeProvider{calls: &calls}, rec)
	err := svc.Embeddings(context.Background(), EmbeddingInput{Key: key, SceneCode: "s", Body: map[string]any{"input": "x"}}, &fakeSink{})
	if err == nil || rec.evs[0].Status != domain.CallFailed {
		t.Fatalf("不支持 embeddings 的供应商应报错并记录失败日志: err=%v", err)
	}
}

func TestEmbeddingsRejectChatScene(t *testing.T) {
	var bodies []map[string]any
	svc := newSvc(runtimeWith(false, 0), embProvider{&bodies}, &recSink{})
	err := svc.Embeddings(context.Background(), EmbeddingInput{Key: key, SceneCode: "s", Body: map[string]any{"input": "x"}}, &fakeSink{})
	if err == nil || len(bodies) != 0 {
		t.Fatalf("推理场景不应能调用 embeddings: err=%v", err)
	}
}

func TestExecuteRejectEmbeddingScene(t *testing.T) {
	var calls []string
	svc := newSvc(embRuntime(), fakeProvider{calls: &calls, content: "x"}, &recSink{})
	err := svc.Execute(context.Background(), in(map[string]any{"text": "x"}, false), &fakeSink{})
	if err == nil || len(calls) != 0 {
		t.Fatalf("嵌入场景不应能走推理端点: err=%v", err)
	}
}
