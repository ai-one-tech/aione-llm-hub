package provider

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"aione-llm-hub/server/internal/usecase/port"
)

func TestOpenAIResponsesInvoke(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = w.Write([]byte(`{"output":[{"type":"reasoning"},{"type":"message","content":[{"type":"output_text","text":"你好"}]}],"usage":{"input_tokens":3,"output_tokens":2}}`))
	}))
	defer srv.Close()
	res, err := OpenAICompat{}.Invoke(context.Background(), &port.UpstreamRequest{Protocol: port.ProtocolResponses, BaseURL: srv.URL + "/v1", Body: map[string]any{"input": "x"}})
	if err != nil {
		t.Fatal(err)
	}
	if path != "/v1/responses" || res.Content != "你好" || res.Usage == nil || res.Usage.TotalTokens != 5 {
		t.Fatalf("path=%s res=%+v", path, res)
	}
}

func TestOpenAIResponsesStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, e := range []string{
			"event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"你\"}\n\n",
			"event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"好\"}\n\n",
			"event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"input_tokens\":4,\"output_tokens\":1,\"total_tokens\":5}}}\n\n",
		} {
			_, _ = w.Write([]byte(e))
		}
	}))
	defer srv.Close()
	st, err := OpenAICompat{}.InvokeStream(context.Background(), &port.UpstreamRequest{Protocol: port.ProtocolResponses, BaseURL: srv.URL, Body: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for {
		if _, err := st.Recv(); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
	}
	if st.Content() != "你好" || st.Usage() == nil || st.Usage().TotalTokens != 5 {
		t.Fatalf("content=%q usage=%+v", st.Content(), st.Usage())
	}
}

func TestAnthropicRejectsResponses(t *testing.T) {
	req := &port.UpstreamRequest{Protocol: port.ProtocolResponses, Body: map[string]any{}}
	var un *port.UnsupportedError
	if _, err := (Anthropic{}).Invoke(context.Background(), req); !errors.As(err, &un) {
		t.Fatalf("Invoke err=%v", err)
	}
	if _, err := (Anthropic{}).InvokeStream(context.Background(), req); !errors.As(err, &un) {
		t.Fatalf("InvokeStream err=%v", err)
	}
}

func TestUsageCacheTokens(t *testing.T) {
	// OpenAI 兼容：prompt_tokens_details.cached_tokens；prompt 口径不变
	u := (&oaiUsage{PromptTokens: 1000, CompletionTokens: 5, TotalTokens: 1005}).toPort()
	if u.CachedTokens != 0 || u.CacheWriteTokens != 0 {
		t.Fatalf("无缓存字段应为 0: %+v", u)
	}
	var o oaiUsage
	if err := json.Unmarshal([]byte(`{"prompt_tokens":1000,"completion_tokens":5,"total_tokens":1005,"prompt_tokens_details":{"cached_tokens":800},"cache_creation_input_tokens":50}`), &o); err != nil {
		t.Fatal(err)
	}
	if u := o.toPort(); u.PromptTokens != 1000 || u.CachedTokens != 800 || u.CacheWriteTokens != 50 {
		t.Fatalf("OpenAI 缓存解析错误: %+v", u)
	}
	// Responses：input_tokens_details.cached_tokens
	var r respUsage
	if err := json.Unmarshal([]byte(`{"input_tokens":10,"output_tokens":2,"total_tokens":12,"input_tokens_details":{"cached_tokens":6}}`), &r); err != nil {
		t.Fatal(err)
	}
	if u := r.toPort(); u.CachedTokens != 6 || u.PromptTokens != 10 {
		t.Fatalf("Responses 缓存解析错误: %+v", u)
	}
	// Anthropic：prompt 含缓存读写，缓存 token 单独带出
	a := anthUsage{InputTokens: 100, OutputTokens: 5, CacheReadInputTokens: 800, CacheCreationInputTokens: 50}
	if u := a.toPort(); u.PromptTokens != 950 || u.CachedTokens != 800 || u.CacheWriteTokens != 50 {
		t.Fatalf("Anthropic 缓存解析错误: %+v", u)
	}
}
