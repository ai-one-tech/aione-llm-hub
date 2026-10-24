package provider

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"aione-llm-hub/server/internal/usecase/port"
)

// 半行、粘包、事件间空行、末尾无空行残余。
func TestEventReaderSplitting(t *testing.T) {
	src := "data: {\"a\":1}\n\n\ndata: {\"b\":2}\n\n: ping\n\ndata: [DONE]"
	er := &eventReader{r: bufio.NewReaderSize(strings.NewReader(src), 16)}
	var got []string
	for {
		ev, err := er.next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, string(ev))
	}
	if len(got) != 4 || !strings.HasPrefix(got[0], "data: {\"a\"") || got[2] != ": ping\n\n" || got[3] != "data: [DONE]" {
		t.Fatalf("got %q", got)
	}
	if _, d := parseEvent([]byte("event: x\ndata: {\"k\":1}\n\n")); string(d) != `{"k":1}` {
		t.Fatalf("data=%s", d)
	}
}

func TestOpenAIInvokeReplacesAuthorization(t *testing.T) {
	var gotAuth, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath = r.Header.Get("Authorization"), r.URL.Path
		io.WriteString(w, `{"choices":[{"message":{"content":"hi"}}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`)
	}))
	defer srv.Close()
	resp, err := OpenAICompat{}.Invoke(context.Background(), &port.UpstreamRequest{
		BaseURL: srv.URL + "/v1/", Credential: "sk-provider", Body: map[string]any{"model": "m"}, IdleTimeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer sk-provider" || gotPath != "/v1/chat/completions" {
		t.Fatalf("auth=%s path=%s", gotAuth, gotPath)
	}
	if resp.Content != "hi" || resp.Usage == nil || resp.Usage.TotalTokens != 5 {
		t.Fatalf("resp=%+v usage=%+v", resp, resp.Usage)
	}
}

func TestOpenAIStreamUsageAndContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fl := w.(http.Flusher)
		for _, s := range []string{
			"data: {\"choices\":[{\"delta\":{\"content\":\"你\"}}]}\n\n",
			"data: {\"choices\":[{\"delta\":{\"content\":\"好\"}}]}\n\n",
			"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":4,\"completion_tokens\":2,\"total_tokens\":6}}\n\n",
			"data: [DONE]\n\n",
		} {
			io.WriteString(w, s)
			fl.Flush()
		}
	}))
	defer srv.Close()
	st, err := OpenAICompat{}.InvokeStream(context.Background(), &port.UpstreamRequest{BaseURL: srv.URL, Body: map[string]any{}, IdleTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	n := 0
	for {
		if _, err := st.Recv(); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		n++
	}
	if n != 4 || st.Content() != "你好" || st.Usage() == nil || st.Usage().TotalTokens != 6 {
		t.Fatalf("n=%d content=%q usage=%+v", n, st.Content(), st.Usage())
	}
}

func TestOpenAIStreamIdleTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\n")
		w.(http.Flusher).Flush()
		time.Sleep(2 * time.Second) // 之后长时间无数据
	}))
	defer srv.Close()
	st, err := OpenAICompat{}.InvokeStream(context.Background(), &port.UpstreamRequest{BaseURL: srv.URL, Body: map[string]any{}, IdleTimeout: 300 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.Recv(); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Recv(); err == nil {
		t.Fatal("应因空闲超时失败")
	}
}

func TestToAnthropicBody(t *testing.T) {
	body := map[string]any{
		"model": "claude", "stream": true, "stream_options": map[string]any{"include_usage": true},
		"temperature": 0.2, "stop": "END",
		"messages": []map[string]string{{"role": "system", "content": "S1"}, {"role": "system", "content": "S2"}, {"role": "user", "content": "hi"}},
	}
	out, err := toAnthropicBody(body)
	if err != nil {
		t.Fatal(err)
	}
	if out["system"] != "S1\n\nS2" || out["max_tokens"] != float64(anthropicMaxTokens) || out["stream"] != true {
		t.Fatalf("out=%v", out)
	}
	if _, ok := out["stream_options"]; ok {
		t.Fatal("不应携带 stream_options")
	}
	if len(out["messages"].([]map[string]any)) != 1 {
		t.Fatalf("system 应被抽出: %v", out["messages"])
	}
	if _, err := toAnthropicBody(map[string]any{"functions": []any{}}); err == nil {
		t.Fatal("旧版 functions 应不支持")
	}
}

func TestAnthropicStreamConversion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, s := range []string{
			"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"model\":\"claude\",\"usage\":{\"input_tokens\":10}}}\n\n",
			"event: ping\ndata: {\"type\":\"ping\"}\n\n",
			"event: content_block_start\ndata: {\"type\":\"content_block_start\"}\n\n",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"Hel\"}}\n\n",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"lo\"}}\n\n",
			"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"max_tokens\"},\"usage\":{\"output_tokens\":7}}\n\n",
			"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n",
		} {
			io.WriteString(w, s)
		}
	}))
	defer srv.Close()
	st, err := Anthropic{}.InvokeStream(context.Background(), &port.UpstreamRequest{BaseURL: srv.URL, Body: map[string]any{"model": "c", "messages": []any{}}, IdleTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var all strings.Builder
	for {
		ev, err := st.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		all.Write(ev)
	}
	out := all.String()
	if st.Content() != "Hello" || st.Usage() == nil || st.Usage().PromptTokens != 10 || st.Usage().CompletionTokens != 7 {
		t.Fatalf("content=%q usage=%+v", st.Content(), st.Usage())
	}
	for _, want := range []string{`"role":"assistant"`, `"content":"Hel"`, `"finish_reason":"length"`, `"total_tokens":17`, "data: [DONE]"} {
		if !strings.Contains(out, want) {
			t.Errorf("输出缺少 %s\n%s", want, out)
		}
	}
}

func TestAnthropicInvokeConversion(t *testing.T) {
	var gotKey, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotPath = r.Header.Get("x-api-key"), r.URL.Path
		io.WriteString(w, `{"id":"msg_1","model":"claude","stop_reason":"end_turn","content":[{"type":"text","text":"ok"}],"usage":{"input_tokens":2,"output_tokens":3}}`)
	}))
	defer srv.Close()
	resp, err := Anthropic{}.Invoke(context.Background(), &port.UpstreamRequest{BaseURL: srv.URL, Credential: "ak", Body: map[string]any{"model": "c", "messages": []any{}}})
	if err != nil {
		t.Fatal(err)
	}
	if gotKey != "ak" || gotPath != "/v1/messages" || resp.Content != "ok" || resp.Usage.TotalTokens != 5 {
		t.Fatalf("key=%s path=%s resp=%+v", gotKey, gotPath, resp)
	}
	if !strings.Contains(string(resp.Body), `"finish_reason":"stop"`) || !strings.Contains(string(resp.Body), `"chat.completion"`) {
		t.Fatalf("body=%s", resp.Body)
	}
}
