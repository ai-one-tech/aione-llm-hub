package provider

import (
	"context"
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
