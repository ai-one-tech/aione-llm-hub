package http

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func newTestSink(t *testing.T) (*ginSink, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/", nil)
	return &ginSink{c: c}, w
}

func mustMessages(t *testing.T, js string) []ChatMessage {
	t.Helper()
	var msgs []ChatMessage
	if err := json.Unmarshal([]byte(js), &msgs); err != nil {
		t.Fatal(err)
	}
	return msgs
}

// sseEvents 解析 SSE 输出为 (event 名, data JSON) 列表。
func sseEvents(t *testing.T, body string) []struct {
	Name string
	Data map[string]any
} {
	t.Helper()
	var out []struct {
		Name string
		Data map[string]any
	}
	for _, block := range strings.Split(strings.TrimSpace(body), "\n\n") {
		var name string
		var data []byte
		for _, line := range strings.Split(block, "\n") {
			if v, ok := strings.CutPrefix(line, "event: "); ok {
				name = v
			}
			if v, ok := strings.CutPrefix(line, "data: "); ok {
				data = []byte(v)
			}
		}
		var m map[string]any
		if len(data) > 0 {
			if err := json.Unmarshal(data, &m); err != nil {
				t.Fatalf("事件 data 不是 JSON: %q", data)
			}
		}
		out = append(out, struct {
			Name string
			Data map[string]any
		}{name, m})
	}
	return out
}

// ---- chat/completions ----

func TestChatMessageKeepsRawFields(t *testing.T) {
	msgs := mustMessages(t, `[{"role":"assistant","content":null,"tool_calls":[{"id":"c1","type":"function","function":{"name":"f","arguments":"{}"}}]},{"role":"tool","tool_call_id":"c1","content":"ok","name":"f"}]`)
	if msgs[0].Role != "assistant" || msgs[0].Raw["tool_calls"] == nil {
		t.Fatalf("应保留 tool_calls: %+v", msgs[0])
	}
	if msgs[1].Raw["tool_call_id"] != "c1" || msgs[1].Raw["name"] != "f" {
		t.Fatalf("应保留 tool_call_id / name: %+v", msgs[1])
	}
}

func TestRawMessagesKeepAllRolesAndFields(t *testing.T) {
	msgs := mustMessages(t, `[
		{"role":"developer","content":"规则"},
		{"role":"user","content":"hi"},
		{"role":"assistant","content":null,"tool_calls":[{"id":"c1"}]},
		{"role":"tool","tool_call_id":"c1","content":"ok"}]`)
	out := rawMessages(msgs)
	if len(out) != 4 {
		t.Fatalf("tool 角色与 tool_calls 消息不应被丢弃: %v", out)
	}
	if out[0]["role"] != "system" {
		t.Errorf("developer 应转为 system: %v", out[0])
	}
	if out[2]["tool_calls"] == nil || out[3]["tool_call_id"] != "c1" {
		t.Errorf("字段丢失: %v", out)
	}
	if msgs[0].Raw["role"] != "developer" {
		t.Error("不应修改原始消息")
	}
}

func TestRawMessagesObjectContentToString(t *testing.T) {
	out := rawMessages(mustMessages(t, `[{"role":"user","content":{"a":1}}]`))
	if s, ok := out[0]["content"].(string); !ok || s != `{"a":1}` {
		t.Fatalf("JSON 对象 content 应序列化为字符串: %#v", out[0]["content"])
	}
}

func TestTailMessages(t *testing.T) {
	msgs := mustMessages(t, `[
		{"role":"user","content":{"q":"x"}},
		{"role":"assistant","content":null,"tool_calls":[{"id":"c1"}]},
		{"role":"tool","tool_call_id":"c1","content":"ok"}]`)
	tail := tailMessages(msgs)
	if len(tail) != 2 || tail[0]["tool_calls"] == nil || tail[1]["role"] != "tool" {
		t.Fatalf("tail=%v", tail)
	}
	if got := tailMessages(mustMessages(t, `[{"role":"user","content":"x"}]`)); len(got) != 0 {
		t.Fatalf("最后一条 user 之后没有消息时应为空: %v", got)
	}
	if got := tailMessages(mustMessages(t, `[{"role":"assistant","content":"x"}]`)); got != nil {
		t.Fatalf("没有 user 消息时应为 nil: %v", got)
	}
}

func TestResolveInputToolLoopRawMode(t *testing.T) {
	msgs := mustMessages(t, `[
		{"role":"user","content":"项目有哪些功能"},
		{"role":"assistant","content":null,"tool_calls":[{"id":"c1"}]},
		{"role":"tool","tool_call_id":"c1","content":"ok"}]`)
	vars, raw := resolveInput(msgs)
	if vars != nil || len(raw) == 0 {
		t.Fatalf("纯文本 user 消息应走原样转发: vars=%v raw=%v", vars, raw)
	}
}

func TestPassthroughFields(t *testing.T) {
	sink, _ := newTestSink(t)
	sink.c.Set(ctxRawBody, []byte(`{"model":"m","messages":[],"stream":true,"debug":true,"biz_id":"b","tools":[{"type":"function"}],"max_tokens":9007199254740993,"temperature":0.5}`))
	got := passthroughFields(sink.c, "model", "messages", "stream", "debug", "biz_id")
	if len(got) != 3 || got["tools"] == nil || got["temperature"] == nil {
		t.Fatalf("got=%v", got)
	}
	b, _ := json.Marshal(got["max_tokens"])
	if string(b) != "9007199254740993" {
		t.Fatalf("大整数应原样保留: %s", b)
	}
	if passthroughFields(sink.c) == nil {
		t.Fatal("不排除任何字段时应返回全部")
	}
	sink.c.Set(ctxRawBody, []byte(`not json`))
	if passthroughFields(sink.c) != nil {
		t.Fatal("非法 JSON 应返回 nil")
	}
}

// ---- responses ----

func TestResponsesExtra(t *testing.T) {
	var raw map[string]any
	_ = json.Unmarshal([]byte(`{
		"model":"m","input":"x","instructions":"i","stream":true,"store":false,
		"previous_response_id":"r","include":["a"],"truncation":"auto",
		"max_output_tokens":256,"temperature":0.3,"parallel_tool_calls":false,"user":"u1",
		"tools":[
			{"type":"function","name":"weather","description":"d","parameters":{"type":"object"},"strict":true},
			{"type":"web_search"}],
		"tool_choice":{"type":"function","name":"weather"},
		"text":{"format":{"type":"json_schema","name":"n","schema":{"type":"object"},"strict":true},"verbosity":"low"},
		"reasoning":{"effort":"high"}}`), &raw)
	out := responsesExtra(raw)

	for _, k := range []string{"model", "input", "instructions", "stream", "max_output_tokens", "text", "reasoning"} {
		if _, ok := out[k]; ok {
			t.Errorf("已转换的字段 %s 不应再透传", k)
		}
	}
	if out["previous_response_id"] != "r" || out["truncation"] != "auto" || out["include"] == nil {
		t.Errorf("无转换的 Responses 字段应原样透传: %v", out)
	}
	if out["temperature"] != 0.3 || out["parallel_tool_calls"] != false || out["user"] != "u1" || out["store"] != false {
		t.Errorf("通用字段应原样透传: %v", out)
	}
	if out["max_tokens"] != float64(256) {
		t.Errorf("max_output_tokens → max_tokens: %v", out["max_tokens"])
	}
	tools := out["tools"].([]any)
	if len(tools) != 2 || tools[1].(map[string]any)["type"] != "web_search" {
		t.Fatalf("内置工具应原样保留: %v", tools)
	}
	fn := tools[0].(map[string]any)["function"].(map[string]any)
	if tools[0].(map[string]any)["type"] != "function" || fn["name"] != "weather" || fn["description"] != "d" || fn["strict"] != true || fn["parameters"] == nil {
		t.Errorf("tools 应转为嵌套结构: %v", tools[0])
	}
	tc := out["tool_choice"].(map[string]any)
	if tc["function"].(map[string]any)["name"] != "weather" {
		t.Errorf("tool_choice=%v", tc)
	}
	rf := out["response_format"].(map[string]any)
	js := rf["json_schema"].(map[string]any)
	if rf["type"] != "json_schema" || js["name"] != "n" || js["strict"] != true || js["schema"] == nil {
		t.Errorf("response_format=%v", rf)
	}
	if out["verbosity"] != "low" || out["reasoning_effort"] != "high" {
		t.Errorf("verbosity / reasoning_effort: %v", out)
	}
}

func TestResponsesExtraToolChoiceWithoutTools(t *testing.T) {
	out := responsesExtra(map[string]any{"tool_choice": "auto", "tools": []any{map[string]any{"type": "web_search"}}})
	if tools, _ := out["tools"].([]any); len(tools) != 1 || out["tool_choice"] != "auto" {
		t.Errorf("内置工具应原样保留: %v", out)
	}
	if _, ok := responsesExtra(map[string]any{"tool_choice": "auto"})["tool_choice"]; ok {
		t.Error("没有 tools 时不应输出 tool_choice")
	}
	if responsesExtra(nil) != nil {
		t.Error("nil 入参应返回 nil")
	}
}

func TestInputMessagesToolCycle(t *testing.T) {
	var input any
	_ = json.Unmarshal([]byte(`[
		{"role":"user","content":[{"type":"input_text","text":"查天气"},{"type":"input_image","image_url":"https://x.test/a.png"}]},
		{"type":"reasoning","summary":[]},
		{"role":"assistant","content":[{"type":"output_text","text":"我来查"}]},
		{"type":"function_call","call_id":"call_1","name":"weather","arguments":"{\"city\":\"北京\"}"},
		{"type":"function_call","call_id":"call_2","name":"time","arguments":"{}"},
		{"type":"function_call_output","call_id":"call_1","output":"晴"},
		{"type":"function_call_output","call_id":"call_2","output":{"t":"12:00"}}]`), &input)
	msgs, err := inputMessages(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 4 {
		t.Fatalf("reasoning 应跳过，function_call 应并入 assistant: %d %+v", len(msgs), msgs)
	}
	parts := msgs[0].Raw["content"].([]any)
	img := parts[1].(map[string]any)
	if parts[0].(map[string]any)["type"] != "text" || img["type"] != "image_url" || img["image_url"].(map[string]any)["url"] != "https://x.test/a.png" {
		t.Errorf("内容片段转换错误: %v", parts)
	}
	a := msgs[1].Raw
	if a["role"] != "assistant" || a["content"] != "我来查" {
		t.Errorf("assistant content 应为字符串: %v", a)
	}
	calls := a["tool_calls"].([]any)
	if len(calls) != 2 {
		t.Fatalf("紧跟 assistant 的 function_call 应合并: %v", calls)
	}
	c0 := calls[0].(map[string]any)
	if c0["id"] != "call_1" || c0["type"] != "function" || c0["function"].(map[string]any)["arguments"] != `{"city":"北京"}` {
		t.Errorf("tool_call=%v", c0)
	}
	if msgs[2].Role != "tool" || msgs[2].Raw["tool_call_id"] != "call_1" || msgs[2].Raw["content"] != "晴" {
		t.Errorf("tool 消息=%+v", msgs[2])
	}
	if msgs[3].Raw["content"] != `{"t":"12:00"}` {
		t.Errorf("非字符串 output 应序列化: %v", msgs[3].Raw["content"])
	}
}

func TestInputMessagesStandaloneToolCall(t *testing.T) {
	msgs, err := inputMessages([]any{map[string]any{"type": "function_call", "call_id": "c", "name": "f", "arguments": "{}"}})
	if err != nil || len(msgs) != 1 || msgs[0].Role != "assistant" || msgs[0].Raw["content"] != nil {
		t.Fatalf("单独的 function_call 应生成 content 为 null 的 assistant: %v %+v", err, msgs)
	}
	if _, err := inputMessages(123); err == nil {
		t.Fatal("非法 input 应报错")
	}
	if m, err := inputMessages(nil); err != nil || m != nil {
		t.Fatalf("nil input 应允许: %v %v", m, err)
	}
}

func TestResponsesSinkNonStreamToolCalls(t *testing.T) {
	inner, w := newTestSink(t)
	s := newResponsesSink(inner, "scene")
	body := `{"id":"x","model":"up","created":1,"trace_id":"tr_1","choices":[{"message":{"role":"assistant","content":null,"tool_calls":[
		{"id":"call_1","type":"function","function":{"name":"weather","arguments":"{\"city\":\"北京\"}"}}]},"finish_reason":"tool_calls"}],
		"usage":{"prompt_tokens":5,"completion_tokens":3}}`
	if err := s.WriteJSON(200, []byte(body)); err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Status string           `json:"status"`
		Output []map[string]any `json:"output"`
		Trace  string           `json:"trace_id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Output) != 1 || resp.Output[0]["type"] != "function_call" {
		t.Fatalf("只有工具调用时不应有空消息项: %v", resp.Output)
	}
	it := resp.Output[0]
	if it["call_id"] != "call_1" || it["name"] != "weather" || it["arguments"] != `{"city":"北京"}` || it["status"] != "completed" {
		t.Fatalf("function_call=%v", it)
	}
	if resp.Status != "completed" || resp.Trace != "tr_1" {
		t.Fatalf("resp=%+v", resp)
	}
}

func TestResponsesSinkNonStreamTextAndEmpty(t *testing.T) {
	inner, w := newTestSink(t)
	s := newResponsesSink(inner, "scene")
	_ = s.WriteJSON(200, []byte(`{"choices":[{"message":{"content":"你好","tool_calls":[{"id":"c","function":{"name":"f","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`))
	var resp struct {
		Output []map[string]any `json:"output"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if len(resp.Output) != 2 || resp.Output[0]["type"] != "message" || resp.Output[1]["type"] != "function_call" {
		t.Fatalf("文本在前、工具调用在后: %v", resp.Output)
	}

	inner2, w2 := newTestSink(t)
	_ = newResponsesSink(inner2, "scene").WriteJSON(200, []byte(`{"choices":[{"message":{"content":""},"finish_reason":"stop"}]}`))
	var empty struct {
		Output []map[string]any `json:"output"`
	}
	_ = json.Unmarshal(w2.Body.Bytes(), &empty)
	if len(empty.Output) != 1 || empty.Output[0]["type"] != "message" {
		t.Fatalf("无任何输出时保留空消息: %v", empty.Output)
	}
}

func chatChunk(delta string, finish string) []byte {
	f := "null"
	if finish != "" {
		f = `"` + finish + `"`
	}
	return []byte(`data: {"id":"x","model":"up","created":1,"choices":[{"delta":` + delta + `,"finish_reason":` + f + `}]}` + "\n\n")
}

func TestResponsesSinkStreamToolCalls(t *testing.T) {
	inner, w := newTestSink(t)
	s := newResponsesSink(inner, "scene")
	_ = s.BeginStream()
	for _, ev := range [][]byte{
		chatChunk(`{"role":"assistant","content":"稍等"}`, ""),
		chatChunk(`{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"weather","arguments":""}}]}`, ""),
		chatChunk(`{"tool_calls":[{"index":0,"function":{"arguments":"{\"city\":"}}]}`, ""),
		chatChunk(`{"tool_calls":[{"index":0,"function":{"arguments":"\"北京\"}"}}]}`, ""),
		chatChunk(`{"tool_calls":[{"index":1,"id":"call_2","type":"function","function":{"name":"time","arguments":"{}"}}]}`, ""),
		chatChunk(`{}`, "tool_calls"),
		[]byte("data: [DONE]\n\n"),
	} {
		if err := s.WriteEvent(ev); err != nil {
			t.Fatal(err)
		}
	}
	evs := sseEvents(t, w.Body.String())

	var names []string
	var argDeltas []string
	var done map[string]any
	for _, e := range evs {
		names = append(names, e.Name)
		if e.Name == "response.function_call_arguments.delta" && e.Data["output_index"] == float64(1) {
			argDeltas = append(argDeltas, e.Data["delta"].(string))
		}
		if e.Name == "response.completed" {
			done = e.Data
		}
	}
	got := strings.Join(names, ",")
	for _, want := range []string{"response.created", "response.output_text.delta", "response.output_item.added", "response.function_call_arguments.delta", "response.function_call_arguments.done", "response.completed"} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少事件 %s: %s", want, got)
		}
	}
	if strings.Join(argDeltas, "") != `{"city":"北京"}` {
		t.Errorf("参数增量拼接错误: %v", argDeltas)
	}
	if done == nil {
		t.Fatal("缺少 response.completed")
	}
	output := done["response"].(map[string]any)["output"].([]any)
	if len(output) != 3 {
		t.Fatalf("应为 1 条消息 + 2 个工具调用: %v", output)
	}
	if output[0].(map[string]any)["type"] != "message" {
		t.Errorf("output[0]=%v", output[0])
	}
	f1 := output[1].(map[string]any)
	f2 := output[2].(map[string]any)
	if f1["type"] != "function_call" || f1["call_id"] != "call_1" || f1["name"] != "weather" || f1["arguments"] != `{"city":"北京"}` {
		t.Errorf("output[1]=%v", f1)
	}
	if f2["call_id"] != "call_2" || f2["name"] != "time" || f2["arguments"] != "{}" {
		t.Errorf("output[2]=%v", f2)
	}
	// output_index：消息 0，工具 1、2
	idx := map[string]float64{}
	for _, e := range evs {
		if e.Name == "response.output_item.added" {
			it := e.Data["item"].(map[string]any)
			idx[it["type"].(string)+"/"+it["id"].(string)[:2]] = e.Data["output_index"].(float64)
		}
	}
	if idx["message/ms"] != 0 {
		t.Errorf("output_index=%v", idx)
	}
}

func TestResponsesSinkStreamToolOnlyHasNoEmptyMessage(t *testing.T) {
	inner, w := newTestSink(t)
	s := newResponsesSink(inner, "scene")
	_ = s.BeginStream()
	_ = s.WriteEvent(chatChunk(`{"tool_calls":[{"index":0,"id":"c","type":"function","function":{"name":"f","arguments":"{}"}}]}`, ""))
	_ = s.WriteEvent(chatChunk(`{}`, "tool_calls"))
	_ = s.WriteEvent([]byte("data: [DONE]\n\n"))
	for _, e := range sseEvents(t, w.Body.String()) {
		if e.Name == "response.content_part.added" || e.Name == "response.output_text.done" {
			t.Fatalf("纯工具调用不应出现文本消息事件: %s", e.Name)
		}
		if e.Name == "response.output_item.added" && e.Data["output_index"] != float64(0) {
			t.Fatalf("工具调用应占用 output_index 0: %v", e.Data)
		}
	}
}

func TestResponsesSinkStreamEmptyKeepsMessage(t *testing.T) {
	inner, w := newTestSink(t)
	s := newResponsesSink(inner, "scene")
	_ = s.BeginStream()
	_ = s.WriteEvent(chatChunk(`{"role":"assistant"}`, "stop"))
	_ = s.WriteEvent([]byte("data: [DONE]\n\n"))
	var sawDone bool
	for _, e := range sseEvents(t, w.Body.String()) {
		if e.Name == "response.output_text.done" {
			sawDone = true
		}
	}
	if !sawDone {
		t.Fatal("无任何输出时应保留一条空消息")
	}
}

// ---- anthropic ----

func TestAnthropicExtra(t *testing.T) {
	var raw map[string]any
	_ = json.Unmarshal([]byte(`{
		"model":"m","system":"s","messages":[],"stream":true,
		"max_tokens":512,"temperature":0.1,"top_k":5,"stop_sequences":["x"],
		"metadata":{"user_id":"u1"},"thinking":{"type":"enabled"},
		"tools":[
			{"name":"weather","description":"d","input_schema":{"type":"object","properties":{}}},
			{"type":"web_search_20250305","name":"web_search"}],
		"tool_choice":{"type":"tool","name":"weather","disable_parallel_tool_use":true}}`), &raw)
	out := anthropicExtra(raw)
	for _, k := range []string{"model", "system", "messages", "stream", "metadata", "stop_sequences"} {
		if _, ok := out[k]; ok {
			t.Errorf("Anthropic 专有字段 %s 不应透传", k)
		}
	}
	if _, ok := anthropicExtra(map[string]any{"mcp_servers": []any{map[string]any{"name": "m"}}})["mcp_servers"]; !ok {
		t.Error("mcp_servers 应原样透传")
	}
	if out["max_tokens"] != float64(512) || out["temperature"] != 0.1 || out["top_k"] != float64(5) {
		t.Errorf("通用字段应透传: %v", out)
	}
	if st := out["stop"].([]any); len(st) != 1 || st[0] != "x" || out["user"] != "u1" {
		t.Errorf("stop / user: %v", out)
	}
	tools := out["tools"].([]any)
	if len(tools) != 2 || tools[1].(map[string]any)["type"] != "web_search_20250305" {
		t.Fatalf("内置工具应原样保留: %v", tools)
	}
	if out["thinking"] == nil {
		t.Errorf("无转换的 thinking 应原样透传: %v", out)
	}
	fn := tools[0].(map[string]any)["function"].(map[string]any)
	if fn["name"] != "weather" || fn["description"] != "d" || fn["parameters"] == nil {
		t.Errorf("input_schema → parameters: %v", fn)
	}
	tc := out["tool_choice"].(map[string]any)
	if tc["function"].(map[string]any)["name"] != "weather" || out["parallel_tool_calls"] != false {
		t.Errorf("tool_choice=%v parallel=%v", tc, out["parallel_tool_calls"])
	}
}

func TestAnthropicExtraToolChoiceModes(t *testing.T) {
	tools := []any{map[string]any{"name": "f", "input_schema": map[string]any{}}}
	for in, want := range map[string]string{"any": "required", "auto": "auto", "none": "none"} {
		out := anthropicExtra(map[string]any{"tools": tools, "tool_choice": map[string]any{"type": in}})
		if out["tool_choice"] != want {
			t.Errorf("%s → %v，期望 %s", in, out["tool_choice"], want)
		}
	}
	if out := anthropicExtra(map[string]any{"tool_choice": map[string]any{"type": "any"}}); out["tool_choice"] != nil {
		t.Errorf("没有 tools 时不应输出 tool_choice: %v", out)
	}
}

func TestAnthropicToChatToolCycle(t *testing.T) {
	msgs := mustMessages(t, `[
		{"role":"user","content":[{"type":"text","text":"查天气"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"AAAA"}}]},
		{"role":"assistant","content":[{"type":"thinking","thinking":"x"},{"type":"text","text":"我来查"},{"type":"tool_use","id":"toolu_1","name":"weather","input":{"city":"北京"}}]},
		{"role":"user","content":[
			{"type":"tool_result","tool_use_id":"toolu_1","content":[{"type":"text","text":"晴"}]},
			{"type":"text","text":"谢谢"}]},
		{"role":"assistant","content":"不客气"}]`)
	out := anthropicToChat(msgs)
	if len(out) != 5 {
		t.Fatalf("应为 user / assistant / tool / user / assistant: %d %+v", len(out), out)
	}
	parts := out[0].Raw["content"].([]any)
	img := parts[1].(map[string]any)["image_url"].(map[string]any)
	if img["url"] != "data:image/png;base64,AAAA" {
		t.Errorf("base64 图片应转为 data URL: %v", img)
	}
	a := out[1].Raw
	if a["content"] != "我来查" {
		t.Errorf("thinking 应忽略，文本拼接: %v", a["content"])
	}
	call := a["tool_calls"].([]any)[0].(map[string]any)
	if call["id"] != "toolu_1" || call["function"].(map[string]any)["arguments"] != `{"city":"北京"}` {
		t.Errorf("tool_use → tool_calls: %v", call)
	}
	if out[2].Role != "tool" || out[2].Raw["tool_call_id"] != "toolu_1" || out[2].Raw["content"] != "晴" {
		t.Errorf("tool_result → tool 消息: %+v", out[2])
	}
	if out[3].Role != "user" || textOf0(out[3]) != "谢谢" {
		t.Errorf("tool_result 之外的内容应保留为 user 消息: %+v", out[3])
	}
	if out[4].Raw["content"] != "不客气" {
		t.Errorf("字符串 content 原样: %+v", out[4])
	}
}

func textOf0(m ChatMessage) string {
	s, _ := textOf(m.Content)
	return s
}

func TestAnthropicToChatToolUseOnlyAssistant(t *testing.T) {
	out := anthropicToChat(mustMessages(t, `[{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"f"}]}]`))
	if len(out) != 1 || out[0].Raw["content"] != nil {
		t.Fatalf("纯 tool_use 时 content 应为 null: %+v", out)
	}
	if args := out[0].Raw["tool_calls"].([]any)[0].(map[string]any)["function"].(map[string]any)["arguments"]; args != "{}" {
		t.Errorf("缺少 input 时 arguments 应为 {}: %v", args)
	}
}

func TestAnthropicSinkNonStreamToolUse(t *testing.T) {
	inner, w := newTestSink(t)
	s := newAnthropicSink(inner, "scene")
	body := `{"id":"x","model":"up","choices":[{"message":{"content":"稍等","tool_calls":[
		{"id":"call_1","type":"function","function":{"name":"weather","arguments":"{\"city\":\"北京\"}"}},
		{"id":"call_2","type":"function","function":{"name":"time","arguments":"bad"}}]},"finish_reason":"tool_calls"}],
		"usage":{"prompt_tokens":5,"completion_tokens":3}}`
	if err := s.WriteJSON(200, []byte(body)); err != nil {
		t.Fatal(err)
	}
	var resp struct {
		StopReason string           `json:"stop_reason"`
		Content    []map[string]any `json:"content"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.StopReason != "tool_use" || len(resp.Content) != 3 {
		t.Fatalf("resp=%+v", resp)
	}
	if resp.Content[0]["type"] != "text" || resp.Content[0]["text"] != "稍等" {
		t.Errorf("content[0]=%v", resp.Content[0])
	}
	u := resp.Content[1]
	if u["type"] != "tool_use" || u["id"] != "call_1" || u["name"] != "weather" || u["input"].(map[string]any)["city"] != "北京" {
		t.Errorf("content[1]=%v", u)
	}
	if in := resp.Content[2]["input"].(map[string]any); len(in) != 0 {
		t.Errorf("无法解析的 arguments 应为空对象: %v", in)
	}
}

func TestAnthropicSinkNonStreamToolOnly(t *testing.T) {
	inner, w := newTestSink(t)
	_ = newAnthropicSink(inner, "scene").WriteJSON(200, []byte(`{"choices":[{"message":{"content":null,"tool_calls":[{"id":"c","function":{"name":"f","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`))
	var resp struct {
		Content []map[string]any `json:"content"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if len(resp.Content) != 1 || resp.Content[0]["type"] != "tool_use" {
		t.Fatalf("纯工具调用时不应有空文本块: %v", resp.Content)
	}
}

func TestAnthropicSinkStreamToolUse(t *testing.T) {
	inner, w := newTestSink(t)
	s := newAnthropicSink(inner, "scene")
	_ = s.BeginStream()
	for _, ev := range [][]byte{
		chatChunk(`{"role":"assistant","content":"稍等"}`, ""),
		chatChunk(`{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"weather","arguments":""}}]}`, ""),
		chatChunk(`{"tool_calls":[{"index":0,"function":{"arguments":"{\"city\":"}}]}`, ""),
		chatChunk(`{"tool_calls":[{"index":0,"function":{"arguments":"\"北京\"}"}}]}`, ""),
		chatChunk(`{}`, "tool_calls"),
		[]byte("data: [DONE]\n\n"),
	} {
		if err := s.WriteEvent(ev); err != nil {
			t.Fatal(err)
		}
	}
	evs := sseEvents(t, w.Body.String())

	var seq []string
	var partial strings.Builder
	var stop string
	for _, e := range evs {
		switch e.Name {
		case "content_block_start":
			seq = append(seq, "start:"+e.Data["content_block"].(map[string]any)["type"].(string))
			if e.Data["content_block"].(map[string]any)["type"] == "tool_use" {
				cb := e.Data["content_block"].(map[string]any)
				if cb["id"] != "call_1" || cb["name"] != "weather" || e.Data["index"] != float64(1) {
					t.Errorf("tool_use 块: %v", e.Data)
				}
			}
		case "content_block_stop":
			seq = append(seq, "stop")
		case "content_block_delta":
			d := e.Data["delta"].(map[string]any)
			if d["type"] == "input_json_delta" {
				partial.WriteString(d["partial_json"].(string))
				if e.Data["index"] != float64(1) {
					t.Errorf("input_json_delta 应指向 tool_use 块: %v", e.Data)
				}
			}
		case "message_delta":
			stop = e.Data["delta"].(map[string]any)["stop_reason"].(string)
		}
	}
	if got := strings.Join(seq, ","); got != "start:text,stop,start:tool_use,stop" {
		t.Errorf("块顺序应为文本块关闭后再开 tool_use 块: %s", got)
	}
	if partial.String() != `{"city":"北京"}` {
		t.Errorf("partial_json 拼接错误: %s", partial.String())
	}
	if stop != "tool_use" {
		t.Errorf("stop_reason=%s", stop)
	}
}

func TestAnthropicSinkStreamEmptyKeepsTextBlock(t *testing.T) {
	inner, w := newTestSink(t)
	s := newAnthropicSink(inner, "scene")
	_ = s.BeginStream()
	_ = s.WriteEvent(chatChunk(`{"role":"assistant"}`, "stop"))
	_ = s.WriteEvent([]byte("data: [DONE]\n\n"))
	var starts, stops int
	for _, e := range sseEvents(t, w.Body.String()) {
		switch e.Name {
		case "content_block_start":
			starts++
		case "content_block_stop":
			stops++
		}
	}
	if starts != 1 || stops != 1 {
		t.Fatalf("无任何输出时应保留一个空文本块: start=%d stop=%d", starts, stops)
	}
}
