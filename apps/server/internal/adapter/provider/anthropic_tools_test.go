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

func TestToAnthropicBodyTools(t *testing.T) {
	out, err := toAnthropicBody(map[string]any{
		"model": "c",
		"messages": []any{
			map[string]any{"role": "user", "content": "查天气"},
			map[string]any{"role": "assistant", "content": nil, "tool_calls": []any{
				map[string]any{"id": "call_1", "type": "function", "function": map[string]any{"name": "weather", "arguments": `{"city":"北京"}`}},
				map[string]any{"id": "call_2", "type": "function", "function": map[string]any{"name": "time", "arguments": ""}},
			}},
			map[string]any{"role": "tool", "tool_call_id": "call_1", "content": "晴"},
			map[string]any{"role": "tool", "tool_call_id": "call_2", "content": "12:00"},
		},
		"tools": []any{
			map[string]any{"type": "function", "function": map[string]any{
				"name": "weather", "description": "查天气",
				"parameters": map[string]any{"type": "object", "properties": map[string]any{"city": map[string]any{"type": "string"}}},
			}},
			map[string]any{"type": "function", "function": map[string]any{"name": "time"}},
		},
		"tool_choice":         "required",
		"parallel_tool_calls": false,
	})
	if err != nil {
		t.Fatal(err)
	}
	tools := out["tools"].([]map[string]any)
	if len(tools) != 2 || tools[0]["name"] != "weather" || tools[0]["description"] != "查天气" {
		t.Fatalf("tools=%v", tools)
	}
	if _, ok := tools[0]["input_schema"].(map[string]any)["properties"]; !ok {
		t.Fatalf("parameters 应转为 input_schema: %v", tools[0])
	}
	if s := tools[1]["input_schema"].(map[string]any); s["type"] != "object" {
		t.Fatalf("缺少 parameters 时应补空 object schema: %v", s)
	}
	tc := out["tool_choice"].(map[string]any)
	if tc["type"] != "any" || tc["disable_parallel_tool_use"] != true {
		t.Fatalf("tool_choice=%v", tc)
	}

	msgs := out["messages"].([]map[string]any)
	if len(msgs) != 3 {
		t.Fatalf("两条连续 tool 消息应合并为一条 user: %v", msgs)
	}
	uses := msgs[1]["content"].([]map[string]any)
	if len(uses) != 2 || uses[0]["type"] != "tool_use" || uses[0]["id"] != "call_1" {
		t.Fatalf("tool_use=%v", uses)
	}
	if in := uses[0]["input"].(map[string]any); in["city"] != "北京" {
		t.Fatalf("arguments 应解析为对象: %v", uses[0]["input"])
	}
	if in := uses[1]["input"].(map[string]any); len(in) != 0 {
		t.Fatalf("空 arguments 应为空对象: %v", uses[1]["input"])
	}
	if msgs[1]["role"] != "assistant" {
		t.Fatalf("role=%v", msgs[1]["role"])
	}
	results := msgs[2]["content"].([]map[string]any)
	if msgs[2]["role"] != "user" || len(results) != 2 ||
		results[0]["type"] != "tool_result" || results[0]["tool_use_id"] != "call_1" || results[0]["content"] != "晴" ||
		results[1]["tool_use_id"] != "call_2" {
		t.Fatalf("tool_result=%v", msgs[2])
	}
}

func TestToAnthropicBodyAssistantTextWithToolCalls(t *testing.T) {
	out, err := toAnthropicBody(map[string]any{
		"model": "c",
		"messages": []any{
			map[string]any{"role": "assistant", "content": "我来查", "tool_calls": []any{
				map[string]any{"id": "c1", "type": "function", "function": map[string]any{"name": "f", "arguments": "{}"}},
			}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	blocks := out["messages"].([]map[string]any)[0]["content"].([]map[string]any)
	if len(blocks) != 2 || blocks[0]["type"] != "text" || blocks[0]["text"] != "我来查" || blocks[1]["type"] != "tool_use" {
		t.Fatalf("应先文本后 tool_use: %v", blocks)
	}
}

func TestToAnthropicToolChoice(t *testing.T) {
	cases := []struct {
		name     string
		choice   any
		parallel any
		want     string // type；空表示 nil
		wantName any
	}{
		{"auto", "auto", nil, "auto", nil},
		{"none", "none", nil, "none", nil},
		{"required", "required", nil, "any", nil},
		{"指定函数", map[string]any{"type": "function", "function": map[string]any{"name": "f"}}, nil, "tool", "f"},
		{"未指定且允许并行", nil, true, "", nil},
		{"仅禁用并行", nil, false, "auto", nil},
	}
	for _, c := range cases {
		tc := toAnthropicToolChoice(c.choice, c.parallel)
		if c.want == "" {
			if tc != nil {
				t.Errorf("%s: 应为 nil: %v", c.name, tc)
			}
			continue
		}
		if tc == nil || tc["type"] != c.want || tc["name"] != c.wantName {
			t.Errorf("%s: tool_choice=%v", c.name, tc)
		}
	}
	if tc := toAnthropicToolChoice("none", false); tc["disable_parallel_tool_use"] != nil {
		t.Errorf("none 不应附带 disable_parallel_tool_use: %v", tc)
	}
}

func TestToAnthropicBodyNoToolsNoField(t *testing.T) {
	out, err := toAnthropicBody(map[string]any{"model": "c", "messages": []any{}, "tools": []any{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := out["tools"]; ok {
		t.Fatalf("空 tools 不应输出: %v", out)
	}
	if _, ok := out["tool_choice"]; ok {
		t.Fatalf("无 tools 不应输出 tool_choice: %v", out)
	}
}

func TestAnthropicInvokeToolUse(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		io.WriteString(w, `{"id":"m","model":"c","stop_reason":"tool_use","content":[{"type":"text","text":"稍等"},{"type":"tool_use","id":"toolu_1","name":"weather","input":{"city":"北京"}}],"usage":{"input_tokens":1,"output_tokens":2}}`)
	}))
	defer srv.Close()
	resp, err := Anthropic{}.Invoke(context.Background(), &port.UpstreamRequest{BaseURL: srv.URL, Body: map[string]any{
		"model": "c", "messages": []any{map[string]any{"role": "user", "content": "hi"}},
		"tools": []any{map[string]any{"type": "function", "function": map[string]any{"name": "weather"}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if ts, _ := gotBody["tools"].([]any); len(ts) != 1 {
		t.Fatalf("上游应收到 tools: %v", gotBody)
	}
	var r struct {
		Choices []struct {
			FinishReason string         `json:"finish_reason"`
			Message      map[string]any `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(resp.Body, &r); err != nil {
		t.Fatal(err)
	}
	ch := r.Choices[0]
	if ch.FinishReason != "tool_calls" || ch.Message["content"] != "稍等" {
		t.Fatalf("choice=%+v", ch)
	}
	calls := ch.Message["tool_calls"].([]any)
	fn := calls[0].(map[string]any)["function"].(map[string]any)
	if calls[0].(map[string]any)["id"] != "toolu_1" || fn["name"] != "weather" || fn["arguments"] != `{"city":"北京"}` {
		t.Fatalf("tool_calls=%v", calls)
	}
}

func TestAnthropicInvokeToolUseOnlyContentNull(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"id":"m","model":"c","stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"f","input":{}}],"usage":{"input_tokens":1,"output_tokens":2}}`)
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
	if c, ok := r.Choices[0].Message["content"]; !ok || c != nil {
		t.Fatalf("纯工具调用时 content 应为 null: %v", r.Choices[0].Message)
	}
}

func TestAnthropicStreamToolUse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, s := range []string{
			"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"m\",\"model\":\"c\",\"usage\":{\"input_tokens\":4}}}\n\n",
			"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"稍等\"}}\n\n",
			"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":1,\"content_block\":{\"type\":\"tool_use\",\"id\":\"toolu_1\",\"name\":\"weather\",\"input\":{}}}\n\n",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":1,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"{\\\"city\\\":\"}}\n\n",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":1,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"\\\"北京\\\"}\"}}\n\n",
			"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":2,\"content_block\":{\"type\":\"tool_use\",\"id\":\"toolu_2\",\"name\":\"time\",\"input\":{}}}\n\n",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":2,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"{}\"}}\n\n",
			"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"tool_use\"},\"usage\":{\"output_tokens\":3}}\n\n",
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

	type call struct {
		id, name string
		args     strings.Builder
	}
	calls := map[int]*call{}
	var finish string
	for {
		ev, err := st.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		_, data := parseEvent(ev)
		if len(data) == 0 || string(data) == "[DONE]" {
			continue
		}
		var c struct {
			Choices []struct {
				Delta struct {
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
				FinishReason *string `json:"finish_reason"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(data, &c); err != nil {
			t.Fatal(err)
		}
		for _, ch := range c.Choices {
			if ch.FinishReason != nil {
				finish = *ch.FinishReason
			}
			for _, tc := range ch.Delta.ToolCalls {
				cl := calls[tc.Index]
				if cl == nil {
					cl = &call{}
					calls[tc.Index] = cl
				}
				if tc.ID != "" {
					cl.id = tc.ID
				}
				if tc.Function.Name != "" {
					cl.name = tc.Function.Name
				}
				cl.args.WriteString(tc.Function.Arguments)
			}
		}
	}
	if len(calls) != 2 {
		t.Fatalf("应有 2 个工具调用（index 按工具顺序编号，不含文本块）: %v", calls)
	}
	if c := calls[0]; c.id != "toolu_1" || c.name != "weather" || c.args.String() != `{"city":"北京"}` {
		t.Fatalf("calls[0]=%+v args=%s", c, c.args.String())
	}
	if c := calls[1]; c.id != "toolu_2" || c.name != "time" || c.args.String() != "{}" {
		t.Fatalf("calls[1]=%+v args=%s", c, c.args.String())
	}
	if finish != "tool_calls" {
		t.Fatalf("finish_reason=%q", finish)
	}
	if st.Content() != "稍等" {
		t.Fatalf("content=%q", st.Content())
	}
}
