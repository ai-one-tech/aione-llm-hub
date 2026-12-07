package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"aione-llm-hub/server/internal/usecase/port"
)

const (
	anthropicVersion   = "2023-06-01"
	anthropicMaxTokens = 4096 // Anthropic 要求必填，Scene 参数未给时的兜底
)

// Anthropic 将内部 OpenAI 格式请求/响应与 Anthropic Messages API 双向转换。
type Anthropic struct{}

func anthURL(base string) string {
	b := trimBase(base)
	if strings.HasSuffix(b, "/v1") {
		return b + "/messages"
	}
	return b + "/v1/messages"
}

func anthHeaders(cred string) map[string]string {
	return map[string]string{"x-api-key": cred, "anthropic-version": anthropicVersion}
}

func (Anthropic) RequestURL(base string) string { return anthURL(base) }

func (Anthropic) Headers(cred string) map[string]string {
	h := anthHeaders(cred)
	h["Content-Type"] = "application/json"
	return h
}

// toAnthropicBody 转换请求体；包含不支持的字段（response_format、旧版 functions 等）时返回 UnsupportedError。
// 工具调用：tools / tool_choice / assistant.tool_calls / tool 消息转为 Anthropic 的 tools / tool_choice / tool_use / tool_result。
func toAnthropicBody(body map[string]any) (map[string]any, error) {
	raw, _ := json.Marshal(body)
	var in map[string]any
	_ = json.Unmarshal(raw, &in)

	for _, f := range []string{"functions", "function_call", "response_format"} {
		if _, ok := in[f]; ok {
			return nil, &port.UnsupportedError{Field: f}
		}
	}
	if n, ok := in["n"].(float64); ok && n != 1 {
		return nil, &port.UnsupportedError{Field: "n"}
	}

	out := map[string]any{"model": in["model"]}
	var system []string
	var msgs []map[string]any
	lastIsResults := false // 上一条是否为仅含 tool_result 的 user 消息（连续的 tool 消息合并进同一条）
	if list, ok := in["messages"].([]any); ok {
		for _, it := range list {
			m, _ := it.(map[string]any)
			role, _ := m["role"].(string)
			content, err := toAnthropicContent(m["content"])
			if err != nil {
				return nil, err
			}
			if role == "tool" {
				id, _ := m["tool_call_id"].(string)
				block := map[string]any{"type": "tool_result", "tool_use_id": id, "content": content}
				if lastIsResults {
					last := msgs[len(msgs)-1]
					last["content"] = append(last["content"].([]map[string]any), block)
				} else {
					msgs = append(msgs, map[string]any{"role": "user", "content": []map[string]any{block}})
				}
				lastIsResults = true
				continue
			}
			lastIsResults = false
			if calls, _ := m["tool_calls"].([]any); role == "assistant" && len(calls) > 0 {
				blocks := toolUseBlocks(content, calls)
				msgs = append(msgs, map[string]any{"role": "assistant", "content": blocks})
				continue
			}
			if role == "system" || role == "developer" {
				if t := contentText(content); t != "" {
					system = append(system, t)
				}
				continue
			}
			msgs = append(msgs, map[string]any{"role": role, "content": content})
		}
	}
	out["messages"] = msgs
	if len(system) > 0 {
		out["system"] = strings.Join(system, "\n\n")
	}

	maxTokens := any(float64(anthropicMaxTokens))
	if v, ok := in["max_tokens"]; ok {
		maxTokens = v
	} else if v, ok := in["max_completion_tokens"]; ok {
		maxTokens = v
	}
	out["max_tokens"] = maxTokens
	if tools := toAnthropicTools(in["tools"]); len(tools) > 0 {
		out["tools"] = tools
		if tc := toAnthropicToolChoice(in["tool_choice"], in["parallel_tool_calls"]); tc != nil {
			out["tool_choice"] = tc
		}
	}
	for _, k := range []string{"temperature", "top_p", "top_k", "thinking"} {
		if v, ok := in[k]; ok {
			out[k] = v
		}
	}
	switch s := in["stop"].(type) {
	case string:
		out["stop_sequences"] = []string{s}
	case []any:
		out["stop_sequences"] = s
	}
	if v, ok := in["stream"].(bool); ok && v {
		out["stream"] = true
	}
	return out, nil
}

// toolUseBlocks 把 assistant 的文本内容与 tool_calls 转为 Anthropic 内容块（text + tool_use）。
func toolUseBlocks(content any, calls []any) []map[string]any {
	var blocks []map[string]any
	switch c := content.(type) {
	case string:
		if c != "" {
			blocks = append(blocks, map[string]any{"type": "text", "text": c})
		}
	case []map[string]any:
		blocks = append(blocks, c...)
	}
	for _, it := range calls {
		call, _ := it.(map[string]any)
		fn, _ := call["function"].(map[string]any)
		var input any = map[string]any{}
		if args, _ := fn["arguments"].(string); strings.TrimSpace(args) != "" {
			var v any
			if json.Unmarshal([]byte(args), &v) == nil && v != nil {
				input = v
			}
		}
		blocks = append(blocks, map[string]any{"type": "tool_use", "id": call["id"], "name": fn["name"], "input": input})
	}
	return blocks
}

// toAnthropicTools 把 OpenAI 的 function 工具转为 Anthropic 工具定义（parameters → input_schema）。
func toAnthropicTools(v any) []map[string]any {
	list, _ := v.([]any)
	out := make([]map[string]any, 0, len(list))
	for _, it := range list {
		t, _ := it.(map[string]any)
		fn, _ := t["function"].(map[string]any)
		if fn == nil {
			continue
		}
		tool := map[string]any{"name": fn["name"], "input_schema": fn["parameters"]}
		if fn["parameters"] == nil {
			tool["input_schema"] = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		if d, ok := fn["description"]; ok {
			tool["description"] = d
		}
		out = append(out, tool)
	}
	return out
}

// toAnthropicToolChoice 转换 tool_choice；parallel_tool_calls=false 时附带 disable_parallel_tool_use。
func toAnthropicToolChoice(choice, parallel any) map[string]any {
	var tc map[string]any
	switch c := choice.(type) {
	case string:
		switch c {
		case "auto":
			tc = map[string]any{"type": "auto"}
		case "required":
			tc = map[string]any{"type": "any"}
		case "none":
			tc = map[string]any{"type": "none"}
		}
	case map[string]any:
		if fn, ok := c["function"].(map[string]any); ok {
			tc = map[string]any{"type": "tool", "name": fn["name"]}
		}
	}
	if p, ok := parallel.(bool); ok && !p && (tc == nil || tc["type"] != "none") {
		if tc == nil {
			tc = map[string]any{"type": "auto"}
		}
		tc["disable_parallel_tool_use"] = true
	}
	return tc
}

// toAnthropicContent 把 OpenAI 的 content（字符串或内容块数组）转为 Anthropic content：
// 纯文本保持字符串；含图片时输出块数组。不认识的块类型返回 UnsupportedError，避免静默丢内容。
func toAnthropicContent(c any) (any, error) {
	switch v := c.(type) {
	case nil:
		return "", nil
	case string:
		return v, nil
	case []any:
		blocks := make([]map[string]any, 0, len(v))
		textOnly := true
		for _, it := range v {
			p, _ := it.(map[string]any)
			typ, _ := p["type"].(string)
			switch typ {
			case "text", "input_text", "output_text":
				t, _ := p["text"].(string)
				blocks = append(blocks, map[string]any{"type": "text", "text": t})
			case "image_url", "input_image":
				img, err := toAnthropicImage(p["image_url"])
				if err != nil {
					return nil, err
				}
				blocks = append(blocks, img)
				textOnly = false
			case "file", "input_file":
				doc, err := toAnthropicDocument(p)
				if err != nil {
					return nil, err
				}
				blocks = append(blocks, doc)
				textOnly = false
			default:
				return nil, &port.UnsupportedError{Field: "content[" + typ + "]"}
			}
		}
		if textOnly {
			var sb strings.Builder
			for i, b := range blocks {
				if i > 0 {
					sb.WriteString("\n")
				}
				sb.WriteString(b["text"].(string))
			}
			return sb.String(), nil
		}
		return blocks, nil
	}
	return nil, &port.UnsupportedError{Field: "content"}
}

// toAnthropicImage 转换 image_url（字符串，或 {"url": ...}）：data URL 走 base64，其余走 url。
func toAnthropicImage(v any) (map[string]any, error) {
	var url string
	switch x := v.(type) {
	case string:
		url = x
	case map[string]any:
		url, _ = x["url"].(string)
	}
	if url == "" {
		return nil, &port.UnsupportedError{Field: "content[image_url]"}
	}
	if rest, ok := strings.CutPrefix(url, "data:"); ok {
		meta, data, found := strings.Cut(rest, ",")
		mime, _, _ := strings.Cut(meta, ";")
		if !found || mime == "" || !strings.HasSuffix(meta, ";base64") {
			return nil, &port.UnsupportedError{Field: "content[image_url]"}
		}
		return map[string]any{"type": "image", "source": map[string]any{"type": "base64", "media_type": mime, "data": data}}, nil
	}
	return map[string]any{"type": "image", "source": map[string]any{"type": "url", "url": url}}, nil
}

// toAnthropicDocument 转换 file / input_file 片段：data URL 走 base64，file_url 走 url；
// file_id 是 OpenAI 侧的文件引用，Anthropic 无法解析，返回 UnsupportedError。
func toAnthropicDocument(p map[string]any) (map[string]any, error) {
	file := p
	if f, ok := p["file"].(map[string]any); ok {
		file = f
	}
	field := "content[" + p["type"].(string) + "]"
	var src map[string]any
	if data, _ := file["file_data"].(string); data != "" {
		rest, ok := strings.CutPrefix(data, "data:")
		meta, b64, found := strings.Cut(rest, ",")
		mime, _, _ := strings.Cut(meta, ";")
		if !ok || !found || mime == "" || !strings.HasSuffix(meta, ";base64") {
			return nil, &port.UnsupportedError{Field: field}
		}
		src = map[string]any{"type": "base64", "media_type": mime, "data": b64}
	} else if u, _ := file["file_url"].(string); u != "" {
		src = map[string]any{"type": "url", "url": u}
	} else {
		return nil, &port.UnsupportedError{Field: field}
	}
	doc := map[string]any{"type": "document", "source": src}
	if name, _ := file["filename"].(string); name != "" {
		doc["title"] = name
	}
	return doc, nil
}

// contentText 取 content 中的纯文本（system 只接受文本）。
func contentText(c any) string {
	switch v := c.(type) {
	case string:
		return v
	case []map[string]any:
		var parts []string
		for _, b := range v {
			if t, _ := b["text"].(string); t != "" {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

func mapStopReason(r string) string {
	switch r {
	case "max_tokens":
		return "length"
	case "tool_use":
		return "tool_calls"
	case "refusal":
		return "content_filter"
	case "", "end_turn", "stop_sequence":
		return "stop"
	}
	return r
}

type anthUsage struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
}

// promptTokens 与 OpenAI 口径一致：prompt_tokens 含缓存写入与缓存命中的 token
// （Anthropic 的 input_tokens 仅统计未命中缓存的部分）。
func (u anthUsage) promptTokens() int {
	return u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens
}

func (u anthUsage) toPort() *port.Usage {
	p := u.promptTokens()
	return &port.Usage{PromptTokens: p, CompletionTokens: u.OutputTokens, TotalTokens: p + u.OutputTokens,
		CachedTokens: u.CacheReadInputTokens, CacheWriteTokens: u.CacheCreationInputTokens}
}

func usageJSON(u anthUsage) map[string]any {
	p := u.promptTokens()
	return map[string]any{
		"prompt_tokens": p, "completion_tokens": u.OutputTokens, "total_tokens": p + u.OutputTokens,
		"prompt_tokens_details": map[string]any{"cached_tokens": u.CacheReadInputTokens},
	}
}

// merge 用事件中出现的非零字段覆盖累计值（message_delta 的 usage 为累计值，且可能只带部分字段）。
func (u *anthUsage) merge(n anthUsage) {
	if n.InputTokens > 0 {
		u.InputTokens = n.InputTokens
	}
	if n.OutputTokens > 0 {
		u.OutputTokens = n.OutputTokens
	}
	if n.CacheCreationInputTokens > 0 {
		u.CacheCreationInputTokens = n.CacheCreationInputTokens
	}
	if n.CacheReadInputTokens > 0 {
		u.CacheReadInputTokens = n.CacheReadInputTokens
	}
}

func (Anthropic) Invoke(ctx context.Context, req *port.UpstreamRequest) (*port.UpstreamResponse, error) {
	if req.Protocol == port.ProtocolResponses {
		return nil, &port.UnsupportedError{Field: "Responses 协议（Anthropic 供应商仅支持 chat/completions 与 messages 入口）"}
	}
	body, err := toAnthropicBody(req.Body)
	if err != nil {
		return nil, err
	}
	b, meta, err := postJSON(ctx, anthURL(req.BaseURL), anthHeaders(req.Credential), body, req.IdleTimeout)
	if err != nil {
		return nil, err
	}
	var r struct {
		ID         string `json:"id"`
		Model      string `json:"model"`
		StopReason string `json:"stop_reason"`
		Content    []struct {
			Type     string          `json:"type"`
			Text     string          `json:"text"`
			Thinking string          `json:"thinking"`
			ID       string          `json:"id"`
			Name     string          `json:"name"`
			Input    json.RawMessage `json:"input"`
		} `json:"content"`
		Usage anthUsage `json:"usage"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, &port.UpstreamError{Err: fmt.Errorf("解析 Anthropic 响应失败: %w", err)}
	}
	var text, reasoning strings.Builder
	var calls []any
	for _, c := range r.Content {
		switch c.Type {
		case "text":
			text.WriteString(c.Text)
		case "thinking":
			reasoning.WriteString(c.Thinking)
		case "tool_use":
			args := string(c.Input)
			if strings.TrimSpace(args) == "" {
				args = "{}"
			}
			calls = append(calls, map[string]any{
				"id": c.ID, "type": "function", "function": map[string]any{"name": c.Name, "arguments": args},
			})
		}
	}
	msg := map[string]any{"role": "assistant", "content": text.String()}
	if len(calls) > 0 {
		msg["tool_calls"] = calls
		if text.Len() == 0 {
			msg["content"] = nil
		}
	}
	if reasoning.Len() > 0 {
		msg["reasoning_content"] = reasoning.String()
	}
	out, _ := json.Marshal(map[string]any{
		"id": r.ID, "object": "chat.completion", "created": time.Now().Unix(), "model": r.Model,
		"choices": []any{map[string]any{
			"index": 0, "finish_reason": mapStopReason(r.StopReason),
			"message": msg,
		}},
		"usage": usageJSON(r.Usage),
	})
	return &port.UpstreamResponse{Body: out, Usage: r.Usage.toPort(), Content: text.String(), Meta: meta}, nil
}

// anthState 流式转换状态。
type anthState struct {
	id, model string
	created   int64
	usage     anthUsage
	finish    string
	toolIdx   map[int]int // Anthropic 内容块 index → chat tool_calls index
}

func (s *anthState) chunk(delta map[string]any, finish any) []byte {
	b, _ := json.Marshal(map[string]any{
		"id": s.id, "object": "chat.completion.chunk", "created": s.created, "model": s.model,
		"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}},
	})
	return append(append([]byte("data: "), b...), '\n', '\n')
}

// convert 将一个 Anthropic 事件转换为 0..n 个 OpenAI SSE 事件；text 为本事件产出的文本增量。
func (s *anthState) convert(name string, data []byte) (events [][]byte, text string, err error) {
	if name == "" {
		var t struct {
			Type string `json:"type"`
		}
		_ = json.Unmarshal(data, &t)
		name = t.Type
	}
	switch name {
	case "message_start":
		var m struct {
			Message struct {
				ID    string    `json:"id"`
				Model string    `json:"model"`
				Usage anthUsage `json:"usage"`
			} `json:"message"`
		}
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, "", err
		}
		s.id, s.model, s.created = m.Message.ID, m.Message.Model, time.Now().Unix()
		s.usage.merge(m.Message.Usage)
		return [][]byte{s.chunk(map[string]any{"role": "assistant", "content": ""}, nil)}, "", nil
	case "content_block_start":
		var b struct {
			Index        int `json:"index"`
			ContentBlock struct {
				Type string `json:"type"`
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"content_block"`
		}
		if err := json.Unmarshal(data, &b); err != nil {
			return nil, "", err
		}
		if b.ContentBlock.Type != "tool_use" {
			return nil, "", nil
		}
		if s.toolIdx == nil {
			s.toolIdx = map[int]int{}
		}
		ti := len(s.toolIdx)
		s.toolIdx[b.Index] = ti
		call := map[string]any{
			"index": ti, "id": b.ContentBlock.ID, "type": "function",
			"function": map[string]any{"name": b.ContentBlock.Name, "arguments": ""},
		}
		return [][]byte{s.chunk(map[string]any{"tool_calls": []any{call}}, nil)}, "", nil
	case "content_block_delta":
		var d struct {
			Index int `json:"index"`
			Delta struct {
				Type        string `json:"type"`
				Text        string `json:"text"`
				Thinking    string `json:"thinking"`
				PartialJSON string `json:"partial_json"`
			} `json:"delta"`
		}
		if err := json.Unmarshal(data, &d); err != nil {
			return nil, "", err
		}
		switch d.Delta.Type {
		case "text_delta":
			return [][]byte{s.chunk(map[string]any{"content": d.Delta.Text}, nil)}, d.Delta.Text, nil
		case "input_json_delta":
			ti, ok := s.toolIdx[d.Index]
			if !ok {
				return nil, "", nil
			}
			call := map[string]any{"index": ti, "function": map[string]any{"arguments": d.Delta.PartialJSON}}
			return [][]byte{s.chunk(map[string]any{"tool_calls": []any{call}}, nil)}, "", nil
		case "thinking_delta":
			// 思考内容不计入 content（日志/估算 token 只看正文），仅以 reasoning_content 透传
			return [][]byte{s.chunk(map[string]any{"reasoning_content": d.Delta.Thinking}, nil)}, "", nil
		}
		return nil, "", nil
	case "message_delta":
		var d struct {
			Delta struct {
				StopReason string `json:"stop_reason"`
			} `json:"delta"`
			Usage anthUsage `json:"usage"`
		}
		if err := json.Unmarshal(data, &d); err != nil {
			return nil, "", err
		}
		s.usage.merge(d.Usage)
		s.finish = mapStopReason(d.Delta.StopReason)
		return [][]byte{s.chunk(map[string]any{}, s.finish)}, "", nil
	case "message_stop":
		u, _ := json.Marshal(map[string]any{
			"id": s.id, "object": "chat.completion.chunk", "created": s.created, "model": s.model,
			"choices": []any{}, "usage": usageJSON(s.usage),
		})
		return [][]byte{append(append([]byte("data: "), u...), '\n', '\n'), []byte("data: [DONE]\n\n")}, "", nil
	case "error":
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		return nil, "", fmt.Errorf("Anthropic 流式错误: %s", e.Error.Message)
	}
	return nil, "", nil // ping、content_block_stop 等无需输出
}

type anthropicStream struct {
	core     *streamCore
	st       anthState
	queue    [][]byte
	content  strings.Builder
	gotUsage bool
}

func (Anthropic) InvokeStream(ctx context.Context, req *port.UpstreamRequest) (port.UpstreamStream, error) {
	if req.Protocol == port.ProtocolResponses {
		return nil, &port.UnsupportedError{Field: "Responses 协议（Anthropic 供应商仅支持 chat/completions 与 messages 入口）"}
	}
	body, err := toAnthropicBody(req.Body)
	if err != nil {
		return nil, err
	}
	body["stream"] = true
	core, err := openStream(ctx, anthURL(req.BaseURL), anthHeaders(req.Credential), body, req.IdleTimeout)
	if err != nil {
		return nil, err
	}
	return &anthropicStream{core: core}, nil
}

func (s *anthropicStream) Recv() ([]byte, error) {
	for len(s.queue) == 0 {
		ev, err := s.core.next()
		if err != nil {
			return nil, err
		}
		name, data := parseEvent(ev)
		if len(data) == 0 {
			continue
		}
		out, text, err := s.st.convert(name, data)
		if err != nil {
			return nil, &port.UpstreamError{Err: err}
		}
		s.content.WriteString(text)
		if name == "message_delta" {
			s.gotUsage = true
		}
		s.queue = append(s.queue, out...)
	}
	ev := s.queue[0]
	s.queue = s.queue[1:]
	return ev, nil
}

func (s *anthropicStream) Usage() *port.Usage {
	if !s.gotUsage && s.st.usage.InputTokens == 0 {
		return nil
	}
	return s.st.usage.toPort()
}
func (s *anthropicStream) Meta() port.ResponseMeta { return s.core.meta }
func (s *anthropicStream) Content() string         { return s.content.String() }
func (s *anthropicStream) Close() error            { s.core.close(); return nil }
