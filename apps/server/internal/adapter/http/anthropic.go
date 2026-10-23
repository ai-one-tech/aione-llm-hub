package http

import (
	"encoding/json"
	"strings"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/gateway"
)

// AnthropicRequest Anthropic Messages API 入口请求体；除 model/system/messages/stream 外的字段均被忽略。
type AnthropicRequest struct {
	Model string `json:"model"`
	// System 顶层系统提示，字符串或 text 块数组；仅在原样透传（user 消息为非 JSON 文本）时作为首条 system 消息，渲染模板时被忽略。
	System   any           `json:"system"`
	Messages []ChatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
	Debug    bool          `json:"debug"`  // true 时响应附带发给上游的请求参数（不含凭证）
	BizID    string        `json:"biz_id"` // 业务关联 ID，写入调用日志；缺省时取请求头 X-Biz-Id
}

// AnthropicErrorResponse Anthropic 风格错误体。
type AnthropicErrorResponse struct {
	Type  string             `json:"type"`
	Error AnthropicErrorBody `json:"error"`
}

type AnthropicErrorBody struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	TraceID string `json:"trace_id,omitempty"` // 调用日志的 traceId；请求未进入调用链路时为空
}

// anthropicToken 取 API Key：优先 x-api-key（官方 SDK 默认），其次 Authorization: Bearer。
func anthropicToken(c *gin.Context) string {
	if k := strings.TrimSpace(c.GetHeader("x-api-key")); k != "" {
		return k
	}
	return bearerToken(c)
}

func anthropicErrorType(status int) string {
	switch status {
	case 400:
		return "invalid_request_error"
	case 401:
		return "authentication_error"
	case 403:
		return "permission_error"
	case 404:
		return "not_found_error"
	case 413:
		return "request_too_large"
	case 429:
		return "rate_limit_error"
	case 529:
		return "overloaded_error"
	}
	if status >= 500 {
		return "api_error"
	}
	return "invalid_request_error"
}

func anthropicError(c *gin.Context, err error) {
	ae := apperr.As(err)
	if ae.Status >= 500 {
		logFail(c, ae)
	}
	c.AbortWithStatusJSON(ae.Status, AnthropicErrorResponse{
		Type:  "error",
		Error: AnthropicErrorBody{Type: anthropicErrorType(ae.Status), Message: ae.Message, TraceID: c.Writer.Header().Get("X-Trace-Id")},
	})
}

// messages Anthropic Messages API 兼容入口
//
//	@Summary		Anthropic Messages 兼容入口
//	@Description	与 /v1/chat/completions 共用同一条调用链路（鉴权、Scene、渲染、重试/降级、日志）：model 填 sceneCode；变量均可选（缺失用默认值、可不传）：最后一条 user 消息为 JSON 对象时作为变量渲染模板；为非 JSON 文本时不渲染模板，system 与 messages 原样传给上游；max_tokens、temperature 等参数被忽略，图片/tool 等非文本块被忽略；鉴权接受 x-api-key 或 Authorization: Bearer；响应为 Anthropic 格式（非流式为 message 对象，stream=true 时为 message_start 等 SSE 事件）；debug=true 时响应附带发给上游的请求参数（非流式为顶层 debug 字段，流式为首个 debug 事件）；错误为 Anthropic 风格
//	@Tags			anthropic
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		AnthropicRequest	true	"Anthropic Messages 格式请求"
//	@Success		200		{object}	map[string]any
//	@Failure		400		{object}	AnthropicErrorResponse
//	@Failure		401		{object}	AnthropicErrorResponse
//	@Router			/v1/messages [post]
func (h *gatewayHandler) messages(c *gin.Context) {
	key, err := h.svc.Authenticate(c.Request.Context(), anthropicToken(c))
	if err != nil {
		anthropicError(c, err)
		return
	}
	var req AnthropicRequest
	if err := h.readJSON(c, &req); err != nil {
		anthropicError(c, err)
		return
	}
	if strings.TrimSpace(req.Model) == "" {
		anthropicError(c, apperr.BadRequest("model 必填，应填写 sceneCode"))
		return
	}
	bizID, err := bizIDOf(c, req.BizID)
	if err != nil {
		anthropicError(c, err)
		return
	}
	vars, raw := resolveInput(req.Messages)
	if len(raw) > 0 {
		if sys, _ := textOf(req.System); strings.TrimSpace(sys) != "" {
			raw = append([]domain.PromptMessage{{Role: "system", Content: sys}}, raw...)
		}
	}
	sink := newAnthropicSink(&ginSink{c: c}, req.Model)
	logDebug := h.logDebugOn(req.Debug)
	ch, cb := clientRequest(c, logDebug)
	err = h.svc.Execute(c.Request.Context(), gateway.Input{
		Key: key, SceneCode: req.Model, Variables: vars, Messages: raw, Stream: req.Stream, EntryType: domain.EntryOpenAI, Source: callSourceOf(c), APIPath: c.Request.URL.Path, BizID: bizID, Debug: req.Debug, LogDebug: logDebug, ClientHeaders: ch, ClientBody: cb,
	}, sink)
	if err != nil {
		if !sink.inner.started {
			anthropicError(c, err)
		}
		return
	}
	_ = sink.finish() // 上游流未以 [DONE] 结束时兜底补发终结事件
}

// ---- chat 协议 → Anthropic 协议转换 ----

// anthropicStopReason 把 chat 的 finish_reason 映射为 Anthropic 的 stop_reason。
func anthropicStopReason(reason string) string {
	switch reason {
	case "length":
		return "max_tokens"
	case "content_filter":
		return "refusal"
	}
	return "end_turn"
}

func anthropicUsage(u *chatUsage) map[string]any {
	if u == nil {
		return map[string]any{"input_tokens": 0, "output_tokens": 0}
	}
	return map[string]any{"input_tokens": u.PromptTokens, "output_tokens": u.CompletionTokens}
}

// anthropicSink 包装 ginSink：Execute 链路产出 chat 格式，这里实时转换为 Anthropic 格式写出。
type anthropicSink struct {
	inner *ginSink
	model string // 请求的 model，上游未返回 model 时兜底

	streaming bool
	begun     bool // 已发出 message_start / content_block_start 前导事件
	done      bool // 已发出终结事件
	msgID     string
	traceID   string
	text      strings.Builder
	finishRsn string
	usage     *chatUsage
}

func newAnthropicSink(inner *ginSink, model string) *anthropicSink {
	return &anthropicSink{inner: inner, model: model}
}

func (s *anthropicSink) SetHeader(k, v string) { s.inner.SetHeader(k, v) }

func (s *anthropicSink) BeginStream() error {
	s.streaming = true
	return s.inner.BeginStream()
}

// WriteJSON 非流式：把 chat completion 转为 message 对象；状态非 200 或无法解析时原样写出。
func (s *anthropicSink) WriteJSON(status int, body []byte) error {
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
	msg := map[string]any{
		"id": newID("msg_"), "type": "message", "role": "assistant", "model": model,
		"content":     []any{map[string]any{"type": "text", "text": text}},
		"stop_reason": anthropicStopReason(reason), "stop_sequence": nil,
		"usage": anthropicUsage(p.Usage),
	}
	if p.TraceID != "" {
		msg["trace_id"] = p.TraceID
	}
	if len(p.Debug) > 0 {
		msg["debug"] = p.Debug
	}
	out, err := json.Marshal(msg)
	if err != nil {
		return s.inner.WriteJSON(status, body)
	}
	return s.inner.WriteJSON(status, out)
}

// emit 写出一个 Anthropic SSE 事件（event 名与 payload.type 一致）。
func (s *anthropicSink) emit(name string, payload map[string]any) error {
	payload["type"] = name
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return s.inner.WriteEvent(append(append([]byte("event: "+name+"\ndata: "), b...), '\n', '\n'))
}

// begin 收到首个有效 chunk 时发出 message_start 与 content_block_start。
func (s *anthropicSink) begin(p *chatPayload) error {
	s.begun = true
	s.msgID = newID("msg_")
	s.traceID = p.TraceID
	if p.Model != "" {
		s.model = p.Model
	}
	msg := map[string]any{
		"id": s.msgID, "type": "message", "role": "assistant", "model": s.model,
		"content": []any{}, "stop_reason": nil, "stop_sequence": nil,
		"usage": map[string]any{"input_tokens": 0, "output_tokens": 0},
	}
	if s.traceID != "" {
		msg["trace_id"] = s.traceID
	}
	if err := s.emit("message_start", map[string]any{"message": msg}); err != nil {
		return err
	}
	return s.emit("content_block_start", map[string]any{
		"index": 0, "content_block": map[string]any{"type": "text", "text": ""},
	})
}

func (s *anthropicSink) WriteEvent(ev []byte) error {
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
			if err := s.emit("content_block_delta", map[string]any{
				"index": 0, "delta": map[string]any{"type": "text_delta", "text": ch.Delta.Content},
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

// complete 发出 content_block_stop、message_delta、message_stop。
func (s *anthropicSink) complete() error {
	if s.done {
		return nil
	}
	if !s.begun {
		if err := s.begin(&chatPayload{}); err != nil {
			return err
		}
	}
	s.done = true
	if err := s.emit("content_block_stop", map[string]any{"index": 0}); err != nil {
		return err
	}
	if err := s.emit("message_delta", map[string]any{
		"delta": map[string]any{"stop_reason": anthropicStopReason(s.finishRsn), "stop_sequence": nil},
		"usage": anthropicUsage(s.usage),
	}); err != nil {
		return err
	}
	return s.emit("message_stop", map[string]any{})
}

// fail 上游流中途异常：发出 error 事件并终结。
func (s *anthropicSink) fail(raw json.RawMessage) error {
	s.done = true
	var e struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(raw, &e)
	return s.emit("error", map[string]any{"error": map[string]any{"type": "api_error", "message": e.Message}})
}

// finish Execute 正常返回后调用：流式且尚未终结时补发终结事件。
func (s *anthropicSink) finish() error {
	if !s.streaming || s.done {
		return nil
	}
	return s.complete()
}
