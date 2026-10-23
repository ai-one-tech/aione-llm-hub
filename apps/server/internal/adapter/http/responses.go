package http

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/secret"
	"aione-llm-hub/server/internal/usecase/gateway"
)

// ResponsesRequest OpenAI Responses API 入口请求体；除 model/input/stream 外的字段均被忽略。
type ResponsesRequest struct {
	Model  string `json:"model"`
	Input  any    `json:"input"` // 文本，或 message 条目数组（content 为文本 / input_text 片段数组 / JSON 对象）；可为空
	Stream bool   `json:"stream"`
	Debug  bool   `json:"debug"`  // true 时响应附带发给上游的请求参数（不含凭证）
	BizID  string `json:"biz_id"` // 业务关联 ID，写入调用日志；缺省时取请求头 X-Biz-Id
	// Instructions 仅在原样透传（user 消息为非 JSON 文本）时作为首条 system 消息，渲染模板时被忽略。
	Instructions string `json:"instructions"`
}

// inputMessages 把 Responses 的 input 归一为 ChatMessage 列表，复用 chat/completions 的变量提取。
// 非 message 条目（如 function_call_output）与网关无关，直接跳过。
func inputMessages(input any) ([]ChatMessage, error) {
	switch v := input.(type) {
	case string:
		return []ChatMessage{{Role: "user", Content: v}}, nil
	case []any:
		msgs := make([]ChatMessage, 0, len(v))
		for _, it := range v {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			if t, _ := m["type"].(string); t != "" && t != "message" {
				continue
			}
			role, _ := m["role"].(string)
			msgs = append(msgs, ChatMessage{Role: role, Content: m["content"]})
		}
		return msgs, nil
	}
	if input == nil {
		return nil, nil // 测试型调用可不传 input
	}
	return nil, apperr.BadRequest("input 应为文本或消息数组")
}

// responses OpenAI Responses API 兼容入口
//
//	@Summary		OpenAI Responses 兼容入口
//	@Description	与 /v1/chat/completions 共用同一条调用链路（鉴权、Scene、渲染、重试/降级、日志）：model 填 sceneCode；变量均可选（缺失用默认值、可不传）：input 中最后一条 user 消息为 JSON 对象时作为变量渲染模板；为非 JSON 文本时不渲染模板，input 与 instructions 原样传给上游；temperature 等参数被忽略；响应为 Responses 格式（非流式为 response 对象，stream=true 时为 response.* SSE 事件）；debug=true 时响应附带发给上游的请求参数（非流式为顶层 debug 字段，流式为首个 debug 事件）；错误为 OpenAI 风格
//	@Tags			openai
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		ResponsesRequest	true	"OpenAI Responses 格式请求"
//	@Success		200		{object}	map[string]any
//	@Failure		400		{object}	OpenAIErrorResponse
//	@Failure		401		{object}	OpenAIErrorResponse
//	@Router			/v1/responses [post]
func (h *gatewayHandler) responses(c *gin.Context) {
	key, err := h.svc.Authenticate(c.Request.Context(), bearerToken(c))
	if err != nil {
		openAIError(c, err)
		return
	}
	var req ResponsesRequest
	if err := h.readJSON(c, &req); err != nil {
		openAIError(c, err)
		return
	}
	if strings.TrimSpace(req.Model) == "" {
		openAIError(c, apperr.BadRequest("model 必填，应填写 sceneCode"))
		return
	}
	bizID, err := bizIDOf(c, req.BizID)
	if err != nil {
		openAIError(c, err)
		return
	}
	msgs, err := inputMessages(req.Input)
	if err != nil {
		openAIError(c, err)
		return
	}
	vars, raw := resolveInput(msgs)
	if len(raw) > 0 && strings.TrimSpace(req.Instructions) != "" {
		raw = append([]domain.PromptMessage{{Role: "system", Content: req.Instructions}}, raw...)
	}
	sink := newResponsesSink(&ginSink{c: c}, req.Model)
	logDebug := h.logDebugOn(req.Debug)
	ch, cb := clientRequest(c, logDebug)
	err = h.svc.Execute(c.Request.Context(), gateway.Input{
		Key: key, SceneCode: req.Model, Variables: vars, Messages: raw, Stream: req.Stream, EntryType: domain.EntryOpenAI, Source: callSourceOf(c), APIPath: c.Request.URL.Path, BizID: bizID, Debug: req.Debug, LogDebug: logDebug, ClientHeaders: ch, ClientBody: cb,
	}, sink)
	if err != nil {
		if !sink.inner.started {
			openAIError(c, err)
		}
		return
	}
	_ = sink.finish() // 上游流未以 [DONE] 结束时兜底补发终结事件
}

// ---- chat 协议 → Responses 协议转换 ----

type chatUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
	PromptDetails    struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}

// chatPayload 上游统一输出的 chat completion / chunk 的并集。
type chatPayload struct {
	ID      string `json:"id"`
	TraceID string `json:"trace_id"`
	Model   string `json:"model"`
	Created int64  `json:"created"`
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
	Usage *chatUsage      `json:"usage"`
	Error json.RawMessage `json:"error"`
	Debug json.RawMessage `json:"debug"`
}

func responsesUsage(u *chatUsage) any {
	if u == nil {
		return nil
	}
	total := u.TotalTokens
	if total == 0 {
		total = u.PromptTokens + u.CompletionTokens
	}
	return map[string]any{
		"input_tokens": u.PromptTokens, "input_tokens_details": map[string]any{"cached_tokens": u.PromptDetails.CachedTokens},
		"output_tokens": u.CompletionTokens, "output_tokens_details": map[string]any{"reasoning_tokens": 0},
		"total_tokens": total,
	}
}

// finishStatus 把 chat 的 finish_reason 映射为 Responses 的状态与 incomplete_details。
func finishStatus(reason string) (string, any) {
	switch reason {
	case "length":
		return "incomplete", map[string]any{"reason": "max_output_tokens"}
	case "content_filter":
		return "incomplete", map[string]any{"reason": "content_filter"}
	}
	return "completed", nil
}

func outputText(text string) map[string]any {
	return map[string]any{"type": "output_text", "text": text, "annotations": []any{}}
}

func messageItem(id, status, text string, withContent bool) map[string]any {
	content := []any{}
	if withContent {
		content = append(content, outputText(text))
	}
	return map[string]any{"id": id, "type": "message", "status": status, "role": "assistant", "content": content}
}

func responseObject(id, model string, created int64, status string, incomplete any, output []any, usage any) map[string]any {
	return map[string]any{
		"id": id, "object": "response", "created_at": created, "status": status, "model": model,
		"error": nil, "incomplete_details": incomplete, "instructions": nil, "metadata": map[string]any{},
		"output": output, "parallel_tool_calls": true, "temperature": nil, "top_p": nil,
		"tool_choice": "auto", "tools": []any{}, "usage": usage,
	}
}

func newID(prefix string) string {
	s, err := secret.RandomHex(12)
	if err != nil {
		s = "000000000000000000000000"
	}
	return prefix + s
}

// responsesSink 包装 ginSink：Execute 链路产出 chat 格式，这里实时转换为 Responses 格式写出。
type responsesSink struct {
	inner *ginSink
	model string // 请求的 model，上游未返回 model 时兜底

	streaming bool
	begun     bool // 已发出 created / output_item.added 等前导事件
	done      bool // 已发出终结事件
	seq       int
	respID    string
	traceID   string
	msgID     string
	created   int64
	text      strings.Builder
	finishRsn string
	usage     *chatUsage
}

func newResponsesSink(inner *ginSink, model string) *responsesSink {
	return &responsesSink{inner: inner, model: model}
}

func (s *responsesSink) SetHeader(k, v string) { s.inner.SetHeader(k, v) }

func (s *responsesSink) BeginStream() error {
	s.streaming = true
	return s.inner.BeginStream()
}

// WriteJSON 非流式：把 chat completion 转为 response 对象；状态非 200 或无法解析时原样写出。
func (s *responsesSink) WriteJSON(status int, body []byte) error {
	var p chatPayload
	if status != 200 || json.Unmarshal(body, &p) != nil {
		return s.inner.WriteJSON(status, body)
	}
	var text, reason string
	if len(p.Choices) > 0 {
		text = p.Choices[0].Message.Content
		if p.Choices[0].FinishReason != nil {
			reason = *p.Choices[0].FinishReason
		}
	}
	model := p.Model
	if model == "" {
		model = s.model
	}
	created := p.Created
	if created == 0 {
		created = time.Now().Unix()
	}
	st, incomplete := finishStatus(reason)
	item := messageItem(newID("msg_"), st, text, true)
	resp := responseObject(newID("resp_"), model, created, st, incomplete, []any{item}, responsesUsage(p.Usage))
	if p.TraceID != "" {
		resp["trace_id"] = p.TraceID
	}
	if len(p.Debug) > 0 {
		resp["debug"] = p.Debug
	}
	out, err := json.Marshal(resp)
	if err != nil {
		return s.inner.WriteJSON(status, body)
	}
	return s.inner.WriteJSON(status, out)
}

// sseData 提取 SSE 事件的 data 载荷（多行以换行连接）。
func sseData(ev []byte) []byte {
	var parts [][]byte
	for _, line := range bytes.Split(ev, []byte("\n")) {
		line = bytes.TrimRight(line, "\r")
		if bytes.HasPrefix(line, []byte("data:")) {
			parts = append(parts, bytes.TrimSpace(line[5:]))
		}
	}
	return bytes.Join(parts, []byte("\n"))
}

// emit 写出一个带 type 与 sequence_number 的 Responses SSE 事件。
func (s *responsesSink) emit(name string, payload map[string]any) error {
	payload["type"] = name
	payload["sequence_number"] = s.seq
	s.seq++
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return s.inner.WriteEvent(append(append([]byte("event: "+name+"\ndata: "), b...), '\n', '\n'))
}

func (s *responsesSink) current(status string, incomplete any, output []any, usage any) map[string]any {
	resp := responseObject(s.respID, s.model, s.created, status, incomplete, output, usage)
	if s.traceID != "" {
		resp["trace_id"] = s.traceID
	}
	return resp
}

// begin 收到首个有效 chunk 时发出前导事件。
func (s *responsesSink) begin(p *chatPayload) error {
	s.begun = true
	s.respID, s.msgID = newID("resp_"), newID("msg_")
	s.traceID = p.TraceID
	s.created = p.Created
	if s.created == 0 {
		s.created = time.Now().Unix()
	}
	if p.Model != "" {
		s.model = p.Model
	}
	if err := s.emit("response.created", map[string]any{"response": s.current("in_progress", nil, []any{}, nil)}); err != nil {
		return err
	}
	if err := s.emit("response.in_progress", map[string]any{"response": s.current("in_progress", nil, []any{}, nil)}); err != nil {
		return err
	}
	if err := s.emit("response.output_item.added", map[string]any{
		"output_index": 0, "item": messageItem(s.msgID, "in_progress", "", false),
	}); err != nil {
		return err
	}
	return s.emit("response.content_part.added", map[string]any{
		"item_id": s.msgID, "output_index": 0, "content_index": 0, "part": outputText(""),
	})
}

func (s *responsesSink) WriteEvent(ev []byte) error {
	if s.done {
		return nil
	}
	data := sseData(ev)
	if len(data) == 0 {
		return nil
	}
	if string(data) == "[DONE]" {
		return s.complete()
	}
	var p chatPayload
	if json.Unmarshal(data, &p) != nil {
		return nil
	}
	if len(p.Debug) > 0 { // debug 事件在首个 chunk 之前，原样以独立事件输出
		return s.inner.WriteEvent(append(append([]byte("event: debug\ndata: "), data...), '\n', '\n'))
	}
	if len(p.Error) > 0 {
		return s.fail(p.Error)
	}
	if !s.begun {
		if err := s.begin(&p); err != nil {
			return err
		}
	}
	if len(p.Choices) > 0 {
		ch := p.Choices[0]
		if ch.Delta.Content != "" {
			s.text.WriteString(ch.Delta.Content)
			if err := s.emit("response.output_text.delta", map[string]any{
				"item_id": s.msgID, "output_index": 0, "content_index": 0, "delta": ch.Delta.Content, "logprobs": []any{},
			}); err != nil {
				return err
			}
		}
		if ch.FinishReason != nil && *ch.FinishReason != "" {
			s.finishRsn = *ch.FinishReason
		}
	}
	if p.Usage != nil {
		s.usage = p.Usage
	}
	return nil
}

// complete 发出收尾事件与终结事件（completed / incomplete）。
func (s *responsesSink) complete() error {
	if s.done {
		return nil
	}
	if !s.begun {
		if err := s.begin(&chatPayload{}); err != nil {
			return err
		}
	}
	s.done = true
	text := s.text.String()
	st, incomplete := finishStatus(s.finishRsn)
	item := messageItem(s.msgID, st, text, true)
	if err := s.emit("response.output_text.done", map[string]any{
		"item_id": s.msgID, "output_index": 0, "content_index": 0, "text": text, "logprobs": []any{},
	}); err != nil {
		return err
	}
	if err := s.emit("response.content_part.done", map[string]any{
		"item_id": s.msgID, "output_index": 0, "content_index": 0, "part": outputText(text),
	}); err != nil {
		return err
	}
	if err := s.emit("response.output_item.done", map[string]any{"output_index": 0, "item": item}); err != nil {
		return err
	}
	name := "response.completed"
	if st == "incomplete" {
		name = "response.incomplete"
	}
	return s.emit(name, map[string]any{"response": s.current(st, incomplete, []any{item}, responsesUsage(s.usage))})
}

// fail 上游流中途异常：发出 error 事件并终结。
func (s *responsesSink) fail(raw json.RawMessage) error {
	s.done = true
	var e struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	}
	_ = json.Unmarshal(raw, &e)
	return s.emit("error", map[string]any{"code": e.Type, "message": e.Message, "param": nil})
}

// finish Execute 正常返回后调用：流式且尚未终结时补发终结事件。
func (s *responsesSink) finish() error {
	if !s.streaming || s.done {
		return nil
	}
	return s.complete()
}
