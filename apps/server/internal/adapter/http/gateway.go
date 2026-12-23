package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/gateway"
)

// ChatMessage OpenAI 消息。content 可为字符串、内容片段数组，或直接为 JSON 对象（网关扩展）。
// Raw 保存消息的全部原始字段（tool_calls、tool_call_id、name 等），转发上游时不丢失。
type ChatMessage struct {
	Role    string         `json:"role"`
	Content any            `json:"content"`
	Raw     map[string]any `json:"-"`
}

// UnmarshalJSON 在解析 role / content 的同时保留消息的完整原始字段。
func (m *ChatMessage) UnmarshalJSON(b []byte) error {
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	m.Raw = raw
	m.Role, _ = raw["role"].(string)
	m.Content = raw["content"]
	return nil
}

// ChatCompletionRequest OpenAI 兼容入口请求体；除 model/messages/stream/debug/biz_id 外的字段（tools、tool_choice 等）原样透传给上游。
type ChatCompletionRequest struct {
	Model    string        `json:"model"`
	Messages []ChatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
	Debug    bool          `json:"debug"`  // true 时响应附带发给上游的请求参数（不含凭证）
	BizID    string        `json:"biz_id"` // 业务关联 ID，写入调用日志；缺省时取请求头 X-Biz-Id
}

// ModelListResponse OpenAI 模型列表格式。
type ModelListResponse struct {
	Object string      `json:"object"`
	Data   []ModelInfo `json:"data"`
}

func toModelInfo(info *domain.SceneInfo) ModelInfo {
	vars := make([]ModelVariable, 0, len(info.Variables))
	for _, v := range info.Variables {
		vars = append(vars, ModelVariable{Name: v.Name, Required: v.Required, Default: v.Default, Description: v.Description})
	}
	return ModelInfo{
		ModelListItem: ModelListItem{ID: info.Code, Object: "model", OwnedBy: "aione"},
		TaskType:      info.TaskType, Description: info.Description, Variables: vars,
	}
}

// ModelInfo 模型检索响应：OpenAI 标准字段之外，附带场景描述与生效版本的变量定义。
type ModelInfo struct {
	ModelListItem
	TaskType    string          `json:"task_type"` // chat 推理 / embedding 嵌入（embedding 场景请调用 /v1/embeddings，无变量）
	Description string          `json:"description"`
	Variables   []ModelVariable `json:"variables"`
}

// ModelVariable 场景变量定义。
type ModelVariable struct {
	Name        string  `json:"name"`
	Required    bool    `json:"required"`
	Default     *string `json:"default,omitempty"`
	Description string  `json:"description"`
}

type ModelListItem struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

// OpenAIErrorResponse OpenAI 风格错误体。
type OpenAIErrorResponse struct {
	Error OpenAIErrorBody `json:"error"`
}

type OpenAIErrorBody struct {
	Message string  `json:"message"`
	Type    string  `json:"type"`
	Param   *string `json:"param"`
	Code    string  `json:"code"`
	TraceID string  `json:"trace_id,omitempty"` // 调用日志的 traceId；请求未进入调用链路时为空
}

type gatewayHandler struct {
	svc          *gateway.Service
	maxBodyBytes func() int64 // 每次请求读取，支持运行期调整
	globalDebug  func() bool  // 每次请求读取；为 true 时所有调用记录 debug 日志
}

// logDebugOn 本次调用是否记录原始请求/响应：全局 debug 开启或请求显式 debug=true。
// 全局 debug 只影响日志，不改变响应内容（避免流式出现无 choices 的 debug 事件，导致严格 SDK 解析失败）。
func (h *gatewayHandler) logDebugOn(reqDebug bool) bool {
	return (h.globalDebug != nil && h.globalDebug()) || reqDebug
}

// ---- Sink：流式写出与 Flush 在适配层实现 ----

type ginSink struct {
	c       *gin.Context
	started bool
}

func (s *ginSink) SetHeader(k, v string) { s.c.Header(k, v) }

func (s *ginSink) WriteJSON(status int, body []byte) error {
	s.started = true
	s.c.Data(status, "application/json; charset=utf-8", body)
	return nil
}

func (s *ginSink) BeginStream() error {
	h := s.c.Writer.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	s.c.Status(http.StatusOK)
	s.c.Writer.WriteHeaderNow()
	s.started = true
	return nil
}

func (s *ginSink) WriteEvent(ev []byte) error {
	if _, err := s.c.Writer.Write(ev); err != nil {
		return err
	}
	s.c.Writer.Flush() // 每个事件写出后立即刷新，避免被缓冲
	return nil
}

// ---- 公共 ----

func bearerToken(c *gin.Context) string {
	h := c.GetHeader("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

// callSourceOf 调用来源：请求头 X-Call-Source 精确等于 playground 时为测试调用，其余为 api。
// 该头可被任何调用方携带，仅用于样本筛选，不是安全边界。
func callSourceOf(c *gin.Context) string {
	if strings.TrimSpace(c.GetHeader("X-Call-Source")) == domain.SourcePlayground {
		return domain.SourcePlayground
	}
	return domain.SourceAPI
}

const maxBizIDLen = 128

// bizIDOf 业务关联 ID：优先取请求体 biz_id，缺省时取请求头 X-Biz-Id；超长返回 400。
func bizIDOf(c *gin.Context, body string) (string, error) {
	id := strings.TrimSpace(body)
	if id == "" {
		id = strings.TrimSpace(c.GetHeader("X-Biz-Id"))
	}
	if utf8.RuneCountInString(id) > maxBizIDLen {
		return "", apperr.BadRequest("bizId 过长，最多 128 个字符")
	}
	return id, nil
}

var errBodyTooLarge = apperr.New(http.StatusRequestEntityTooLarge, "payload_too_large", "请求体过大")

// readJSON 读取并解析请求体，超限返回 413。
func (h *gatewayHandler) readJSON(c *gin.Context, v any) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.maxBodyBytes())
	b, err := io.ReadAll(c.Request.Body)
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return errBodyTooLarge
		}
		return apperr.BadRequest("读取请求体失败")
	}
	c.Set(ctxRawBody, b)
	if err := json.Unmarshal(b, v); err != nil {
		return apperr.BadRequest("请求体不是合法 JSON")
	}
	return nil
}

const ctxRawBody = "rawBody"

// clientRequest debug 调用时取客户端原始请求头与请求体（凭证头由 usecase 脱敏）；非 debug 返回空。
func clientRequest(c *gin.Context, debug bool) (map[string]string, string) {
	if !debug {
		return nil, ""
	}
	headers := make(map[string]string, len(c.Request.Header))
	for k, v := range c.Request.Header {
		headers[k] = strings.Join(v, ", ")
	}
	b, _ := c.Get(ctxRawBody)
	body, _ := b.([]byte)
	return headers, string(body)
}

func openAIError(c *gin.Context, err error) {
	ae := apperr.As(err)
	typ, code := "invalid_request_error", ae.Code
	switch ae.Status {
	case 401:
		code = "invalid_api_key"
	case 403:
		typ = "permission_error"
	case 404:
		code = "model_not_found"
	case 429:
		typ = "rate_limit_error"
	default:
		if ae.Status >= 500 {
			typ = "server_error"
		}
	}
	if ae.Status >= 500 {
		logFail(c, ae)
	}
	c.AbortWithStatusJSON(ae.Status, OpenAIErrorResponse{Error: OpenAIErrorBody{Message: ae.Message, Type: typ, Code: code, TraceID: c.Writer.Header().Get("X-Trace-Id")}})
}

// ---- OpenAI 兼容入口 ----

// textOf 取消息 content 的文本；数组形式拼接其中的 text 片段。
func textOf(content any) (string, bool) {
	switch v := content.(type) {
	case string:
		return v, true
	case []any:
		var sb strings.Builder
		for _, p := range v {
			if m, ok := p.(map[string]any); ok {
				if t, ok := m["text"].(string); ok {
					sb.WriteString(t)
				}
			}
		}
		return sb.String(), true
	}
	return "", false
}

// promptMessages 把请求消息转为上游消息：仅保留文本内容；developer 视为 system；其余角色（如 tool）丢弃。
func promptMessages(msgs []ChatMessage) []domain.PromptMessage {
	out := make([]domain.PromptMessage, 0, len(msgs))
	for _, m := range msgs {
		role := m.Role
		if role == "developer" {
			role = "system"
		}
		if role != "system" && role != "user" && role != "assistant" {
			continue
		}
		var text string
		if obj, ok := m.Content.(map[string]any); ok {
			b, _ := json.Marshal(obj)
			text = string(b)
		} else if t, ok := textOf(m.Content); ok {
			text = t
		} else {
			continue
		}
		out = append(out, domain.PromptMessage{Role: role, Content: text})
	}
	return out
}

// copyMessage 复制消息的全部原始字段；developer 视为 system，JSON 对象形式的 content 序列化为字符串。
func copyMessage(m ChatMessage) map[string]any {
	cp := make(map[string]any, len(m.Raw)+2)
	for k, v := range m.Raw {
		cp[k] = v
	}
	role := m.Role
	if role == "developer" {
		role = "system"
	}
	cp["role"] = role
	if _, ok := cp["content"]; !ok && m.Content != nil {
		cp["content"] = m.Content
	}
	if obj, ok := cp["content"].(map[string]any); ok {
		b, _ := json.Marshal(obj)
		cp["content"] = string(b)
	}
	return cp
}

// rawMessages 原样转发模式下发给上游的消息：保留每条消息的全部字段（含 tool 角色与 tool_calls）。
func rawMessages(msgs []ChatMessage) []map[string]any {
	out := make([]map[string]any, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, copyMessage(m))
	}
	return out
}

// lastUserMedia 取最后一条 user 消息 content 数组里的多媒体片段（图片、音频、视频、文件）。
// 变量模式下这些片段由网关挂到渲染后的最后一条 user 消息上；片段原样保留（含 x_source_url 扩展字段）。
func lastUserMedia(msgs []ChatMessage) []map[string]any {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role != "user" {
			continue
		}
		parts, ok := msgs[i].Content.([]any)
		if !ok {
			return nil
		}
		var out []map[string]any
		for _, p := range parts {
			if m, ok := p.(map[string]any); ok {
				if gateway.IsMediaPart(m) {
					out = append(out, m)
				}
			}
		}
		return out
	}
	return nil
}

// tailMessages 渲染 Scene 模板时，最后一条 user 消息之后的 assistant / tool 消息（工具调用续接），
// 追加在模板消息之后，使「模型发起工具调用 → 返回工具结果」的多轮流程可以继续。
func tailMessages(msgs []ChatMessage) []map[string]any {
	last := -1
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			last = i
			break
		}
	}
	if last < 0 {
		return nil
	}
	var out []map[string]any
	for _, m := range msgs[last+1:] {
		if m.Role == "assistant" || m.Role == "tool" {
			out = append(out, copyMessage(m))
		}
	}
	return out
}

// passthroughFields 取客户端请求体的其余字段（排除网关自身消费的字段），原样透传给上游。
func passthroughFields(c *gin.Context, exclude ...string) map[string]any {
	b, _ := c.Get(ctxRawBody)
	body, _ := b.([]byte)
	var m map[string]any
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber() // 保留数字原样，避免大整数被转为浮点
	if err := dec.Decode(&m); err != nil {
		return nil
	}
	for _, k := range exclude {
		delete(m, k)
	}
	return m
}

// resolveInput 由最后一条 user 消息决定调用方式（变量全部可选，便于测试型调用）：
//   - 没有 user 消息、或内容为空：无变量，按 Scene 模板及变量默认值渲染；
//   - content 是 JSON 对象（或文本内容解析为 JSON 对象）：作为变量渲染 Scene 模板，缺失的变量用默认值；
//   - 其余文本：不渲染模板，所有消息原样作为上游消息（raw 非空）。
func resolveInput(msgs []ChatMessage) (vars map[string]any, raw []domain.PromptMessage) {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role != "user" {
			continue
		}
		if obj, ok := msgs[i].Content.(map[string]any); ok {
			return obj, nil
		}
		text, ok := textOf(msgs[i].Content)
		if !ok || strings.TrimSpace(text) == "" {
			return nil, nil
		}
		var obj map[string]any
		dec := json.NewDecoder(strings.NewReader(strings.TrimSpace(text)))
		if err := dec.Decode(&obj); err == nil && obj != nil && !dec.More() {
			return obj, nil
		}
		return nil, promptMessages(msgs)
	}
	return nil, nil
}

// chatCompletions OpenAI 兼容入口
//
//	@Summary		OpenAI 兼容入口
//	@Description	model 填 sceneCode（取生效版本）或 sceneCode@v<版本号>（指定版本）；变量均可选（缺失用默认值、可不传）：最后一条 user 消息为 JSON 对象时作为变量渲染模板；为非 JSON 文本时不渲染模板，消息（含 tool_calls / tool 消息等全部字段）原样传给上游；tools、tool_choice 等其余请求字段原样透传，与场景调用参数同名的字段以场景配置为准；debug=true 时响应附带发给上游的请求参数（非流式为顶层 debug 字段，流式为首个 data 事件）；错误为 OpenAI 风格
//	@Tags			openai
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		ChatCompletionRequest	true	"OpenAI 格式请求"
//	@Success		200		{object}	map[string]any
//	@Failure		400		{object}	OpenAIErrorResponse
//	@Failure		401		{object}	OpenAIErrorResponse
//	@Router			/v1/chat/completions [post]
func (h *gatewayHandler) chatCompletions(c *gin.Context) {
	key, err := h.svc.Authenticate(c.Request.Context(), bearerToken(c))
	if err != nil {
		openAIError(c, err)
		return
	}
	var req ChatCompletionRequest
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
	vars, raw := resolveInput(req.Messages)
	sink := &ginSink{c: c}
	logDebug := h.logDebugOn(req.Debug)
	ch, cb := clientRequest(c, logDebug)
	in := gateway.Input{
		Key: key, SceneCode: req.Model, Variables: vars, Messages: raw, Stream: req.Stream, EntryType: domain.EntryOpenAI, Source: callSourceOf(c), APIPath: c.Request.URL.Path, ClientIP: c.ClientIP(), BizID: bizID, Debug: req.Debug, LogDebug: logDebug, ClientHeaders: ch, ClientBody: cb,
		Extra: passthroughFields(c, "model", "messages", "stream", "debug", "biz_id"),
	}
	if len(raw) > 0 {
		in.RawMessages = rawMessages(req.Messages)
	} else {
		in.MediaParts = lastUserMedia(req.Messages)
		in.TailMessages = tailMessages(req.Messages)
	}
	err = h.svc.Execute(c.Request.Context(), in, sink)
	if err != nil && !sink.started {
		openAIError(c, err)
	}
}

// embeddings OpenAI 兼容 embeddings 透传
//
//	@Summary		OpenAI 兼容 embeddings
//	@Description	model 填 sceneCode（取生效版本）或 sceneCode@v<版本号>（指定版本）的主模型（失败时降级到备用模型）；除 model 被替换为上游模型名外，请求体原样透传、响应原样返回，不渲染模板、不合并场景调用参数。调用上下文写入调用日志
//	@Tags			openai
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		map[string]any	true	"OpenAI embeddings 请求（model、input 必填）"
//	@Success		200		{object}	map[string]any
//	@Failure		400		{object}	OpenAIErrorResponse
//	@Failure		401		{object}	OpenAIErrorResponse
//	@Router			/v1/embeddings [post]
func (h *gatewayHandler) embeddings(c *gin.Context) {
	key, err := h.svc.Authenticate(c.Request.Context(), bearerToken(c))
	if err != nil {
		openAIError(c, err)
		return
	}
	var req struct {
		Model string `json:"model"`
		Input any    `json:"input"`
		BizID string `json:"biz_id"`
	}
	if err := h.readJSON(c, &req); err != nil {
		openAIError(c, err)
		return
	}
	if strings.TrimSpace(req.Model) == "" {
		openAIError(c, apperr.BadRequest("model 必填，应填写 sceneCode"))
		return
	}
	if req.Input == nil {
		openAIError(c, apperr.BadRequest("input 必填"))
		return
	}
	bizID, err := bizIDOf(c, req.BizID)
	if err != nil {
		openAIError(c, err)
		return
	}
	logDebug := h.logDebugOn(false)
	ch, cb := clientRequest(c, true) // 上下文日志始终记录客户端请求
	sink := &ginSink{c: c}
	in := gateway.EmbeddingInput{
		Key: key, SceneCode: req.Model, Body: passthroughFields(c, "biz_id"), BizID: bizID, Source: callSourceOf(c),
		APIPath: c.Request.URL.Path, ClientIP: c.ClientIP(), ClientHeaders: ch, ClientBody: cb, LogDebug: logDebug,
	}
	if err := h.svc.Embeddings(c.Request.Context(), in, sink); err != nil && !sink.started {
		openAIError(c, err)
	}
}

// models 模型发现
//
//	@Summary	当前 API Key 可调用的 sceneCode 列表（每项附带场景描述 description 与生效版本的变量定义 variables）
//	@Tags		openai
//	@Security	BearerAuth
//	@Produce	json
//	@Success	200	{object}	ModelListResponse
//	@Failure	401	{object}	OpenAIErrorResponse
//	@Router		/v1/models [get]
func (h *gatewayHandler) models(c *gin.Context) {
	key, err := h.svc.Authenticate(c.Request.Context(), bearerToken(c))
	if err != nil {
		openAIError(c, err)
		return
	}
	infos, err := h.svc.ListScenes(c.Request.Context(), key)
	if err != nil {
		openAIError(c, err)
		return
	}
	data := make([]ModelInfo, 0, len(infos))
	for i := range infos {
		data = append(data, toModelInfo(&infos[i]))
	}
	c.JSON(200, ModelListResponse{Object: "list", Data: data})
}

// model 按 ID 检索模型
//
//	@Summary	按 sceneCode 检索模型（当前 API Key 须有权调用）；额外返回场景描述与生效版本的变量定义 variables
//	@Tags		openai
//	@Security	BearerAuth
//	@Produce	json
//	@Param		model	path		string	true	"sceneCode，或 sceneCode@v<版本号> 指定版本（返回该版本的变量定义）"
//	@Success	200		{object}	ModelInfo
//	@Failure	401		{object}	OpenAIErrorResponse
//	@Failure	404		{object}	OpenAIErrorResponse
//	@Router		/v1/models/{model} [get]
func (h *gatewayHandler) model(c *gin.Context) {
	key, err := h.svc.Authenticate(c.Request.Context(), bearerToken(c))
	if err != nil {
		openAIError(c, err)
		return
	}
	id := c.Param("model")
	info, err := h.svc.DescribeScene(c.Request.Context(), key, id)
	if err != nil {
		openAIError(c, err)
		return
	}
	c.JSON(200, toModelInfo(info))
}
