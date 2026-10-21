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

// toAnthropicBody 转换请求体；包含不支持的字段（工具调用等）时返回 UnsupportedError。
func toAnthropicBody(body map[string]any) (map[string]any, error) {
	raw, _ := json.Marshal(body)
	var in map[string]any
	_ = json.Unmarshal(raw, &in)

	for _, f := range []string{"tools", "tool_choice", "functions", "function_call", "response_format"} {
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
	if list, ok := in["messages"].([]any); ok {
		for _, it := range list {
			m, _ := it.(map[string]any)
			role, _ := m["role"].(string)
			content, _ := m["content"].(string)
			if role == "system" {
				system = append(system, content)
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
	for _, k := range []string{"temperature", "top_p"} {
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

func mapStopReason(r string) string {
	switch r {
	case "max_tokens":
		return "length"
	case "tool_use":
		return "tool_calls"
	case "", "end_turn", "stop_sequence":
		return "stop"
	}
	return r
}

type anthUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

func (u anthUsage) toPort() *port.Usage {
	return &port.Usage{PromptTokens: u.InputTokens, CompletionTokens: u.OutputTokens, TotalTokens: u.InputTokens + u.OutputTokens}
}

func usageJSON(u anthUsage) map[string]any {
	return map[string]any{"prompt_tokens": u.InputTokens, "completion_tokens": u.OutputTokens, "total_tokens": u.InputTokens + u.OutputTokens}
}

func (Anthropic) Invoke(ctx context.Context, req *port.UpstreamRequest) (*port.UpstreamResponse, error) {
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
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage anthUsage `json:"usage"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, &port.UpstreamError{Err: fmt.Errorf("解析 Anthropic 响应失败: %w", err)}
	}
	var text strings.Builder
	for _, c := range r.Content {
		if c.Type == "text" {
			text.WriteString(c.Text)
		}
	}
	out, _ := json.Marshal(map[string]any{
		"id": r.ID, "object": "chat.completion", "created": time.Now().Unix(), "model": r.Model,
		"choices": []any{map[string]any{
			"index": 0, "finish_reason": mapStopReason(r.StopReason),
			"message": map[string]any{"role": "assistant", "content": text.String()},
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
		s.usage.InputTokens = m.Message.Usage.InputTokens
		return [][]byte{s.chunk(map[string]any{"role": "assistant", "content": ""}, nil)}, "", nil
	case "content_block_delta":
		var d struct {
			Delta struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"delta"`
		}
		if err := json.Unmarshal(data, &d); err != nil {
			return nil, "", err
		}
		if d.Delta.Type != "text_delta" {
			return nil, "", nil
		}
		return [][]byte{s.chunk(map[string]any{"content": d.Delta.Text}, nil)}, d.Delta.Text, nil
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
		if d.Usage.OutputTokens > 0 {
			s.usage.OutputTokens = d.Usage.OutputTokens
		}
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
	return nil, "", nil // ping、content_block_start/stop 等无需输出
}

type anthropicStream struct {
	core     *streamCore
	st       anthState
	queue    [][]byte
	content  strings.Builder
	gotUsage bool
}

func (Anthropic) InvokeStream(ctx context.Context, req *port.UpstreamRequest) (port.UpstreamStream, error) {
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
