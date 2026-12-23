package http

import (
	"strings"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/gateway"
	"aione-llm-hub/server/internal/usecase/port"
)

// ResponsesRequest OpenAI Responses API 入口请求体；除这里列出的字段外，tools、tool_choice、temperature 等其余字段原样透传给上游。
type ResponsesRequest struct {
	Model  string `json:"model"`
	Input  any    `json:"input"` // 文本，或 input 条目数组（message、function_call、function_call_output、reasoning 等）；可为空
	Stream bool   `json:"stream"`
	Debug  bool   `json:"debug"`  // true 时响应附带发给上游的请求参数（不含凭证）
	BizID  string `json:"biz_id"` // 业务关联 ID，写入调用日志；缺省时取请求头 X-Biz-Id
	// Instructions 非模板模式（user 消息为非 JSON 文本）时原样透传给上游；渲染模板时被忽略。
	Instructions string `json:"instructions"`
}

// inputItems 把 Responses 的 input 归一为条目数组；字符串视为一条 user 消息。
func inputItems(input any) ([]map[string]any, error) {
	switch v := input.(type) {
	case nil:
		return nil, nil // 测试型调用可不传 input
	case string:
		return []map[string]any{{"role": "user", "content": v}}, nil
	case []any:
		items := make([]map[string]any, 0, len(v))
		for _, it := range v {
			if m, ok := it.(map[string]any); ok {
				items = append(items, m)
			}
		}
		return items, nil
	}
	return nil, apperr.BadRequest("input 应为文本或条目数组")
}

func isMessageItem(m map[string]any) bool {
	typ, _ := m["type"].(string)
	return typ == "" || typ == "message"
}

// itemMessages 取 input 中的 message 条目，用于复用 chat 入口的变量提取（resolveInput / lastUserMedia）。
func itemMessages(items []map[string]any) []ChatMessage {
	msgs := make([]ChatMessage, 0, len(items))
	for _, m := range items {
		if !isMessageItem(m) {
			continue
		}
		role, _ := m["role"].(string)
		msgs = append(msgs, ChatMessage{Role: role, Content: m["content"], Raw: m})
	}
	return msgs
}

// itemsAfterLastUser 最后一条 user 消息之后的条目（assistant 消息、function_call、function_call_output、reasoning 等），
// 渲染模板时追加在模板消息之后，使工具调用的多轮流程可以继续。
func itemsAfterLastUser(items []map[string]any) []map[string]any {
	for i := len(items) - 1; i >= 0; i-- {
		if role, _ := items[i]["role"].(string); isMessageItem(items[i]) && role == "user" {
			return items[i+1:]
		}
	}
	return nil
}

// responses OpenAI Responses API 兼容入口
//
//	@Summary		OpenAI Responses 兼容入口
//	@Description	与 /v1/chat/completions 共用鉴权、Scene、渲染、重试/降级、日志，但上游使用 Responses 协议（供应商的 /responses），请求与响应均不做协议转换：model 填 sceneCode（取生效版本）或 sceneCode@v<版本号>（指定版本）；变量均可选（缺失用默认值、可不传）：input 中最后一条 user 消息为 JSON 对象时作为变量渲染模板（instructions 被忽略，最后一条 user 消息之后的条目追加在模板消息之后）；为非 JSON 文本时不渲染模板，input 与 instructions 原样传给上游；tools、tool_choice、temperature 等其余请求字段原样透传，与场景调用参数同名的字段以场景配置为准（max_tokens、reasoning_effort 等 chat 字段名会翻译为 Responses 字段）；仅支持 OpenAI 兼容类型的供应商；debug=true 时响应附带发给上游的请求参数（非流式为顶层 debug 字段，流式为首个 debug 事件）；错误为 OpenAI 风格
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
	items, err := inputItems(req.Input)
	if err != nil {
		openAIError(c, err)
		return
	}
	msgs := itemMessages(items)
	vars, raw := resolveInput(msgs)
	exclude := []string{"model", "input", "stream", "debug", "biz_id"}
	if len(raw) > 0 {
		if strings.TrimSpace(req.Instructions) != "" { // 仅用于日志与 token 估算；上游收到的是原始 instructions
			raw = append([]domain.PromptMessage{{Role: "system", Content: req.Instructions}}, raw...)
		}
	} else {
		exclude = append(exclude, "instructions")
	}
	sink := &ginSink{c: c}
	logDebug := h.logDebugOn(req.Debug)
	ch, cb := clientRequest(c, logDebug)
	in := gateway.Input{
		Key: key, SceneCode: req.Model, Variables: vars, Messages: raw, Stream: req.Stream, EntryType: domain.EntryOpenAI, Source: callSourceOf(c), APIPath: c.Request.URL.Path, ClientIP: c.ClientIP(), BizID: bizID, Debug: req.Debug, LogDebug: logDebug, ClientHeaders: ch, ClientBody: cb,
		Protocol: port.ProtocolResponses,
		Extra:    passthroughFields(c, exclude...),
	}
	if len(raw) > 0 {
		in.RawMessages = items
	} else {
		in.MediaParts = lastUserMedia(msgs)
		in.TailMessages = itemsAfterLastUser(items)
	}
	err = h.svc.Execute(c.Request.Context(), in, sink)
	if err != nil && !sink.started {
		openAIError(c, err)
	}
}
