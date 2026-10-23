package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"aione-llm-hub/server/internal/usecase/port"
)

func TestToAnthropicBodyContentArray(t *testing.T) {
	out, err := toAnthropicBody(map[string]any{
		"model": "c",
		"messages": []any{
			map[string]any{"role": "developer", "content": []any{map[string]any{"type": "input_text", "text": "D"}}},
			map[string]any{"role": "user", "content": []any{
				map[string]any{"type": "text", "text": "a"},
				map[string]any{"type": "output_text", "text": "b"},
			}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out["system"] != "D" {
		t.Fatalf("developer 应并入 system: %v", out["system"])
	}
	msgs := out["messages"].([]map[string]any)
	if len(msgs) != 1 || msgs[0]["content"] != "a\nb" {
		t.Fatalf("纯文本数组应拼成字符串: %v", msgs)
	}
}

func TestToAnthropicBodyImage(t *testing.T) {
	out, err := toAnthropicBody(map[string]any{
		"model": "c",
		"messages": []any{map[string]any{"role": "user", "content": []any{
			map[string]any{"type": "text", "text": "look"},
			map[string]any{"type": "image_url", "image_url": map[string]any{"url": "data:image/png;base64,AAAA"}},
			map[string]any{"type": "input_image", "image_url": "https://x.test/a.png"},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	blocks := out["messages"].([]map[string]any)[0]["content"].([]map[string]any)
	if len(blocks) != 3 {
		t.Fatalf("blocks=%v", blocks)
	}
	b64 := blocks[1]["source"].(map[string]any)
	if b64["type"] != "base64" || b64["media_type"] != "image/png" || b64["data"] != "AAAA" {
		t.Fatalf("base64 图片转换错误: %v", b64)
	}
	if u := blocks[2]["source"].(map[string]any); u["type"] != "url" || u["url"] != "https://x.test/a.png" {
		t.Fatalf("url 图片转换错误: %v", u)
	}
}

func TestToAnthropicBodyUnsupportedContent(t *testing.T) {
	for name, c := range map[string]any{
		"未知块类型":         []any{map[string]any{"type": "input_audio"}},
		"非 base64 data": []any{map[string]any{"type": "image_url", "image_url": "data:image/png,xx"}},
		"数字 content":    1,
	} {
		_, err := toAnthropicBody(map[string]any{"messages": []any{map[string]any{"role": "user", "content": c}}})
		var un *port.UnsupportedError
		if err == nil || !asUnsupported(err, &un) {
			t.Errorf("%s: 应返回 UnsupportedError，实际 %v", name, err)
		}
	}
}

func asUnsupported(err error, target **port.UnsupportedError) bool {
	u, ok := err.(*port.UnsupportedError)
	*target = u
	return ok
}

func TestToAnthropicBodyPassthroughThinking(t *testing.T) {
	out, err := toAnthropicBody(map[string]any{
		"model": "c", "messages": []any{},
		"thinking": map[string]any{"type": "enabled", "budget_tokens": 1024}, "top_k": 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	th, _ := out["thinking"].(map[string]any)
	if th["type"] != "enabled" || th["budget_tokens"] != float64(1024) || out["top_k"] != float64(5) {
		t.Fatalf("thinking/top_k 应透传: %v", out)
	}
}

func TestAnthropicUsageCountsCache(t *testing.T) {
	u := anthUsage{InputTokens: 10, OutputTokens: 5, CacheCreationInputTokens: 20, CacheReadInputTokens: 30}
	p := u.toPort()
	if p.PromptTokens != 60 || p.CompletionTokens != 5 || p.TotalTokens != 65 {
		t.Fatalf("prompt 应含缓存 token: %+v", p)
	}
	j := usageJSON(u)
	if j["prompt_tokens"] != 60 || j["prompt_tokens_details"].(map[string]any)["cached_tokens"] != 30 {
		t.Fatalf("usageJSON=%v", j)
	}
}

func TestMapStopReasonRefusal(t *testing.T) {
	if mapStopReason("refusal") != "content_filter" {
		t.Fatal("refusal 应映射为 content_filter")
	}
}

func TestAnthropicInvokeThinkingAndCache(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"id":"m","model":"c","stop_reason":"end_turn","content":[{"type":"thinking","thinking":"hmm"},{"type":"text","text":"ok"}],"usage":{"input_tokens":1,"output_tokens":2,"cache_read_input_tokens":8}}`)
	}))
	defer srv.Close()
	resp, err := Anthropic{}.Invoke(context.Background(), &port.UpstreamRequest{BaseURL: srv.URL, Body: map[string]any{"model": "c", "messages": []any{}}})
	if err != nil {
		t.Fatal(err)
	}
	var r struct {
		Choices []struct {
			Message map[string]any `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(resp.Body, &r); err != nil {
		t.Fatal(err)
	}
	m := r.Choices[0].Message
	if m["content"] != "ok" || m["reasoning_content"] != "hmm" || resp.Content != "ok" {
		t.Fatalf("message=%v content=%q", m, resp.Content)
	}
	if resp.Usage.PromptTokens != 9 || resp.Usage.TotalTokens != 11 {
		t.Fatalf("usage=%+v", resp.Usage)
	}
}

func TestAnthropicStreamThinkingAndCache(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, s := range []string{
			"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"m\",\"model\":\"c\",\"usage\":{\"input_tokens\":4,\"cache_creation_input_tokens\":6,\"cache_read_input_tokens\":10}}}\n\n",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"think\"}}\n\n",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"signature_delta\",\"signature\":\"x\"}}\n\n",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"hi\"}}\n\n",
			"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":3}}\n\n",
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
	if st.Content() != "hi" {
		t.Fatalf("thinking 不应计入 content: %q", st.Content())
	}
	u := st.Usage()
	if u == nil || u.PromptTokens != 20 || u.CompletionTokens != 3 || u.TotalTokens != 23 {
		t.Fatalf("usage=%+v", u)
	}
	for _, want := range []string{`"reasoning_content":"think"`, `"cached_tokens":10`, `"prompt_tokens":20`} {
		if !strings.Contains(out, want) {
			t.Errorf("输出缺少 %s\n%s", want, out)
		}
	}
	if strings.Contains(out, "signature") {
		t.Errorf("signature_delta 不应透出\n%s", out)
	}
}
