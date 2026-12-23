package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/secret"
	"aione-llm-hub/server/internal/usecase/port"
)

// Sink 用例向外产出数据的抽象，避免用例层依赖 gin；流式写出与 Flush 由适配层实现。
type Sink interface {
	SetHeader(key, val string)
	WriteJSON(status int, body []byte) error
	BeginStream() error
	WriteEvent(ev []byte) error
}

// Input 一次调用的入参；两个入口解析出 sceneCode 与变量后复用同一条链路。
type Input struct {
	Key       *domain.ApiKey
	SceneCode string
	Variables map[string]any
	// Messages 非空时原样作为上游消息，不渲染 Scene 模板（调用方传入的非 JSON 文本消息）。
	Messages []domain.PromptMessage
	// RawMessages 非空（与 Messages 同时设置）时，作为上游 messages 原样发出，保留 tool_calls、tool_call_id、
	// 多模态 content 等所有字段；Messages 仅用于日志与 token 估算。
	RawMessages []map[string]any
	// MediaParts 渲染 Scene 模板时，调用方在最后一条 user 消息里附带的多媒体内容片段（图片、音频、视频、文件），
	// 渲染后挂到最后一条 user 消息上；片段上的 x_source_url 扩展字段转发上游前剥离。
	MediaParts []map[string]any
	// TailMessages 渲染 Scene 模板时，追加在模板消息之后的原始消息（工具调用的 assistant/tool 续接消息）。
	TailMessages []map[string]any
	// Extra 调用方请求体中除 model/messages/stream 外的其余字段（tools、tool_choice 等），透传给上游；
	// 与 Scene 调用参数同名时以 Scene 参数为准（模型配置由平台统一管理）。
	Extra map[string]any
	// Protocol 上游协议：空为 chat/completions，port.ProtocolResponses 为 Responses。
	// Responses 时 RawMessages / TailMessages 是 input 条目（message、function_call、reasoning 等）而非 chat 消息。
	Protocol      string
	Stream        bool
	BizID         string
	EntryType     string
	Source        string            // 调用来源，空视为 api
	APIPath       string            // 客户端调用的 API 路径
	ClientIP      string            // 请求方来源 IP
	ClientHeaders map[string]string // debug 时客户端原始请求头
	ClientBody    string            // debug 时客户端原始请求体
	Debug         bool              // 为 true 时在响应中附带发给上游的请求参数（不含凭证），同时记录原始请求/响应
	LogDebug      bool              // 为 true 时仅记录原始请求/响应日志，不改变响应内容（全局 debug 用）
}

type sceneLister interface {
	ListInfos(ctx context.Context, workspaceID int64) ([]domain.SceneInfo, error)
}

// Service 网关调用用例：鉴权 → Scene → 渲染 → 转发（重试/降级）→ 记录。
type Service struct {
	auth      *Authenticator
	scenes    port.SceneLoader
	lister    sceneLister
	providers port.ProviderFactory
	rec       port.CallRecorder
	metrics   port.CallMetrics
	now       func() time.Time
}

func NewService(auth *Authenticator, scenes port.SceneLoader, lister sceneLister, providers port.ProviderFactory, rec port.CallRecorder) *Service {
	if rec == nil {
		rec = NopRecorder{}
	}
	return &Service{auth: auth, scenes: scenes, lister: lister, providers: providers, rec: rec, metrics: port.NopCallMetrics{}, now: time.Now}
}

// SetMetrics 设置实时指标采集端；未设置时不采集。
func (s *Service) SetMetrics(m port.CallMetrics) {
	if m != nil {
		s.metrics = m
	}
}

// NopRecorder 丢弃日志事件。
type NopRecorder struct{}

func (NopRecorder) Record(*domain.CallEvent) {}

func (s *Service) Authenticate(ctx context.Context, rawKey string) (*domain.ApiKey, error) {
	return s.auth.Authenticate(ctx, rawKey)
}

// ListScenes 返回 Key 可调用的场景信息（已有生效版本且在白名单内），含描述与变量定义。
func (s *Service) ListScenes(ctx context.Context, k *domain.ApiKey) ([]domain.SceneInfo, error) {
	infos, err := s.lister.ListInfos(ctx, k.WorkspaceID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	out := make([]domain.SceneInfo, 0, len(infos))
	for _, in := range infos {
		if k.AllowsScene(in.Code) {
			out = append(out, in)
		}
	}
	return out, nil
}

// sourceOf 规整调用来源：仅 playground 被识别，其余一律按 api，避免写入任意取值。
func sourceOf(s string) string {
	if s == domain.SourcePlayground {
		return domain.SourcePlayground
	}
	return domain.SourceAPI
}

// loadScene 解析 model（sceneCode 或 sceneCode@v<N>），校验白名单后加载运行时：
// 无版本后缀取生效版本，有则取指定版本（未归档即可，不要求已生效）。返回 sceneCode（不含版本后缀）。
func (s *Service) loadScene(ctx context.Context, k *domain.ApiKey, model string) (*domain.SceneRuntime, string, error) {
	code, versionNo, err := domain.ParseSceneRef(model)
	if err != nil {
		return nil, "", apperr.BadRequest(err.Error())
	}
	if err := s.auth.CheckScene(k, code); err != nil {
		return nil, code, err
	}
	var rt *domain.SceneRuntime
	if versionNo > 0 {
		rt, err = s.scenes.LoadVersion(ctx, k.WorkspaceID, code, versionNo)
	} else {
		rt, err = s.scenes.Load(ctx, k.WorkspaceID, code)
	}
	if errors.Is(err, domain.ErrNotFound) {
		if versionNo > 0 {
			return nil, code, apperr.NotFound("Scene 不存在或版本 v" + strconv.Itoa(int(versionNo)) + " 不存在")
		}
		return nil, code, apperr.NotFound("Scene 不存在或没有生效版本")
	}
	if err != nil {
		return nil, code, apperr.Internal(err)
	}
	return rt, code, nil
}

// DescribeScene 按 sceneCode 检索场景的描述与生效版本的变量定义（/v1/models/{model}）。
// 不在白名单、不存在或没有生效版本一律按 404 处理，不泄露变量信息。
func (s *Service) DescribeScene(ctx context.Context, k *domain.ApiKey, model string) (*domain.SceneInfo, error) {
	notFound := apperr.NotFound("模型 " + model + " 不存在或无权调用")
	code, versionNo, err := domain.ParseSceneRef(model)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if !k.AllowsScene(code) {
		return nil, notFound
	}
	var rt *domain.SceneRuntime
	if versionNo > 0 {
		rt, err = s.scenes.LoadVersion(ctx, k.WorkspaceID, code, versionNo)
	} else {
		rt, err = s.scenes.Load(ctx, k.WorkspaceID, code)
	}
	if errors.Is(err, domain.ErrNotFound) {
		return nil, notFound
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	vars := rt.Version.Variables
	if vars == nil {
		vars = []domain.VariableDef{}
	}
	return &domain.SceneInfo{Code: domain.SceneRef(rt.Scene.Code, versionNo), TaskType: rt.Scene.TaskType, Description: domain.SceneDisplayDesc(rt.Scene.Name, rt.Scene.Description), Variables: vars}, nil
}

// EstimateTokens 粗略估算：ASCII 约 4 字节/token，其余字符约 1 字符/token。仅用于展示。
func EstimateTokens(s string) int {
	ascii, other := 0, 0
	for _, r := range s {
		if r < utf8.RuneSelf {
			ascii++
		} else {
			other++
		}
	}
	return (ascii+3)/4 + other
}

// upstreamMessages 发往上游的 messages：优先用调用方原始消息（保留全部字段）；
// 渲染模板时在模板消息后追加原始的工具调用续接消息。
func upstreamMessages(in Input, rendered []domain.PromptMessage) any {
	textType := "text"
	if in.Protocol == port.ProtocolResponses {
		textType = "input_text"
	}
	if len(in.RawMessages) > 0 {
		return stripMediaExt(in.RawMessages)
	}
	if len(in.MediaParts) == 0 && len(in.TailMessages) == 0 {
		return rendered
	}
	var out []any
	if len(in.MediaParts) > 0 {
		out = withMedia(rendered, in.MediaParts, textType)
	} else {
		out = make([]any, 0, len(rendered)+len(in.TailMessages))
		for _, m := range rendered {
			out = append(out, m)
		}
	}
	for _, m := range stripMediaExt(in.TailMessages) {
		out = append(out, m)
	}
	return out
}

// BuildUpstreamBody 合并 Scene 调用参数、上游模型名与消息，构造发往上游的请求体（评测回放共用）。
func BuildUpstreamBody(params map[string]any, upstreamModel string, msgs []domain.PromptMessage, stream bool) map[string]any {
	return BuildUpstreamRequest(params, upstreamModel, msgs, nil, stream)
}

// BuildUpstreamRequest 构造上游请求体：先放入调用方透传字段 extra，再用 Scene 调用参数覆盖
// （模型配置以平台为准），最后由网关写入 model / messages / stream。
func BuildUpstreamRequest(params map[string]any, upstreamModel string, messages any, extra map[string]any, stream bool) map[string]any {
	b := map[string]any{}
	for _, src := range []map[string]any{extra, params} {
		for k, v := range src {
			switch k {
			case "model", "messages", "stream", "stream_options":
				continue // 由网关控制
			}
			b[k] = v
		}
	}
	b["model"] = upstreamModel
	b["messages"] = messages
	if stream {
		so := map[string]any{}
		if m, ok := extra["stream_options"].(map[string]any); ok { // 保留调用方的其他 stream_options 字段
			for k, v := range m {
				so[k] = v
			}
		}
		so["include_usage"] = true
		b["stream"] = true
		b["stream_options"] = so
	}
	return b
}

// responsesParams 把 Scene 调用参数（chat 字段名）翻译为 Responses 协议的对应字段，其余参数原样保留。
func responsesParams(params map[string]any) map[string]any {
	out := make(map[string]any, len(params))
	for k, v := range params {
		switch k {
		case "max_tokens", "max_completion_tokens":
			out["max_output_tokens"] = v
		case "reasoning_effort":
			out["reasoning"] = mergeMap(out["reasoning"], map[string]any{"effort": v})
		case "verbosity":
			out["text"] = mergeMap(out["text"], map[string]any{"verbosity": v})
		case "response_format":
			out["text"] = mergeMap(out["text"], map[string]any{"format": responsesFormat(v)})
		default:
			out[k] = v
		}
	}
	return out
}

// responsesFormat chat 的 response_format 转为 text.format：json_schema 的内层字段上移一层。
func responsesFormat(v any) any {
	rf, ok := v.(map[string]any)
	if !ok || rf["type"] != "json_schema" {
		return v
	}
	out := map[string]any{"type": "json_schema"}
	if js, ok := rf["json_schema"].(map[string]any); ok {
		for k, val := range js {
			out[k] = val
		}
	}
	return out
}

func mergeMap(base any, add map[string]any) map[string]any {
	out := map[string]any{}
	if m, ok := base.(map[string]any); ok {
		for k, v := range m {
			out[k] = v
		}
	}
	for k, v := range add {
		out[k] = v
	}
	return out
}

// BuildResponsesRequest 构造 Responses 协议的上游请求体：先放入调用方透传字段 extra，再用 Scene 调用参数
// （翻译为 Responses 字段名后）覆盖，最后由网关写入 model / input / stream。reasoning、text 这类对象字段逐键合并。
func BuildResponsesRequest(params map[string]any, upstreamModel string, input any, extra map[string]any, stream bool) map[string]any {
	b := map[string]any{}
	for _, src := range []map[string]any{extra, responsesParams(params)} {
		for k, v := range src {
			switch k {
			case "model", "input", "stream", "stream_options":
				continue // 由网关控制
			case "reasoning", "text":
				if add, ok := v.(map[string]any); ok {
					b[k] = mergeMap(b[k], add)
					continue
				}
			}
			b[k] = v
		}
	}
	b["model"] = upstreamModel
	b["input"] = input
	if stream {
		b["stream"] = true
	}
	return b
}

// attemptResult 单次上游尝试的结果。
type attemptResult struct {
	started bool // 已向客户端写出数据，之后不得重试/降级
}

// Execute 执行一次调用。返回 error 且 Sink 尚未写出时，由调用方写错误响应。
func (s *Service) Execute(ctx context.Context, in Input, sink Sink) (err error) {
	start := s.now()
	ev := &domain.CallEvent{
		TraceID: "tr_" + mustHex(12), EntryType: in.EntryType, APIPath: in.APIPath, BizID: in.BizID, Source: sourceOf(in.Source), ClientIP: in.ClientIP, WorkspaceID: in.Key.WorkspaceID,
		ApiKeyID: in.Key.ID, SceneCode: in.SceneCode, InputVars: in.Variables, Stream: in.Stream, CreatedAt: start,
	}
	sink.SetHeader("X-Trace-Id", ev.TraceID)
	if in.Debug || in.LogDebug {
		ev.ClientRequest = clientRequestJSON(in)
	}

	rt, code, err := s.loadScene(ctx, in.Key, in.SceneCode)
	if err != nil {
		return err
	}
	ev.SceneCode = code
	if rt.Scene.TaskType == domain.SceneTaskEmbedding {
		return apperr.BadRequest("嵌入场景请调用 /v1/embeddings")
	}
	ev.SceneID, ev.SceneVersionID, ev.VersionNo, ev.ModelID = rt.Scene.ID, rt.Version.ID, rt.Version.VersionNo, rt.Primary.Model.ID

	// 从此处起每次调用都有日志（成功/失败/中断），由守卫统一投递。
	var started bool
	curModel := &rt.Primary.Model // 实际承接调用的模型（降级后切换），用于计费
	tracker := s.metrics.BeginCall(ev.WorkspaceID)
	defer func() {
		ev.LatencyMS = s.now().Sub(start).Milliseconds()
		applyCost(ev, curModel)
		switch {
		case err == nil:
			ev.Status = domain.CallSuccess
		case ctx.Err() != nil:
			ev.Status, ev.ErrorMsg = domain.CallInterrupted, "客户端中断"
		default:
			ev.Status, ev.ErrorMsg = domain.CallFailed, err.Error()
		}
		tracker.Finish(ev)
		s.rec.Record(ev)
	}()

	// 变量全部可选：缺失的变量使用默认值，无默认值按空串替换；传入原始消息时跳过模板渲染。
	rendered := in.Messages
	if len(rendered) == 0 {
		rendered = domain.RenderLenient(rt.Version.Messages, rt.Version.Variables, in.Variables)
	}
	ev.RenderedMessages = rendered
	ev.ImageRefs = mediaRefs(in)

	targets := []*domain.ResolvedModel{&rt.Primary}
	if rt.Fallback != nil {
		targets = append(targets, rt.Fallback)
	}
	upMsgs := upstreamMessages(in, rendered)
	timeout := time.Duration(rt.Version.TimeoutMS) * time.Millisecond
	attempts := 1 + int(rt.Version.RetryTimes)

	var lastErr error
	for i, tgt := range targets {
		ev.ModelID, ev.FallbackUsed = tgt.Model.ID, i > 0
		curModel = &tgt.Model
		tracker.SetTarget(tgt.Provider.ID, tgt.Model.ID)
		prov, perr := s.providers.For(tgt.Provider.Type)
		if perr != nil {
			return apperr.Internal(perr)
		}
		req := &port.UpstreamRequest{
			Protocol: in.Protocol, BaseURL: tgt.Provider.BaseURL, Credential: tgt.Provider.Credential, IdleTimeout: timeout,
		}
		if in.Protocol == port.ProtocolResponses {
			req.Body = BuildResponsesRequest(domain.MergeParams(tgt.Model.DefaultParams, rt.Version.Params), tgt.Model.ModelID, upMsgs, in.Extra, in.Stream)
		} else {
			req.Body = BuildUpstreamRequest(domain.MergeParams(tgt.Model.DefaultParams, rt.Version.Params), tgt.Model.ModelID, upMsgs, in.Extra, in.Stream)
		}
		for a := 0; a < attempts; a++ {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			var res attemptResult
			res, lastErr = s.attempt(ctx, prov, req, in.Stream, in.Debug || in.LogDebug, in.Debug, rendered, ev, sink)
			started = started || res.started
			if lastErr == nil {
				return nil
			}
			if started { // 首字节已发出：只能报错/中断，不再重试或降级
				return lastErr
			}
			var un *port.UnsupportedError
			if errors.As(lastErr, &un) {
				return apperr.BadRequest(un.Error())
			}
			var ue *port.UpstreamError
			if !errors.As(lastErr, &ue) || !ue.Retryable() {
				break // 不可重试的错误直接转降级
			}
		}
	}
	return upstreamFailure(lastErr)
}

func upstreamFailure(err error) error {
	var ue *port.UpstreamError
	if errors.As(err, &ue) && ue.Status > 0 {
		return apperr.New(502, "upstream_error", fmt.Sprintf("上游返回 %d", ue.Status)).Wrap(err)
	}
	return apperr.New(502, "upstream_error", "上游调用失败").Wrap(err)
}

func (s *Service) attempt(ctx context.Context, prov port.Provider, req *port.UpstreamRequest, stream, debug, emit bool,
	rendered []domain.PromptMessage, ev *domain.CallEvent, sink Sink) (attemptResult, error) {

	// 仅 debug 调用记录原始请求/响应，且只保留最后一次尝试
	if debug {
		rb, _ := json.Marshal(req.Body)
		ev.RawRequest, ev.RawResponse = RedactDataURLs(string(rb)), "" // 媒体 base64 不入日志
		ev.RawResponseStatus, ev.RawResponseHeaders = 0, nil
		if u, ok := prov.(port.ResponsesURLer); ok && req.Protocol == port.ProtocolResponses {
			ev.RawRequestPath = u.ResponsesURL(req.BaseURL)
		} else if u, ok := prov.(port.RequestURLer); ok {
			ev.RawRequestPath = u.RequestURL(req.BaseURL)
		}
		ev.RawRequestHeaders = maskedHeaders(prov.Headers(req.Credential))
	}

	if !stream {
		resp, err := prov.Invoke(ctx, req)
		if err != nil {
			if debug {
				recordUpstreamBody(ev, err)
			}
			return attemptResult{}, err
		}
		if debug {
			ev.RawResponse = capRaw(string(resp.Body))
			ev.RawResponseStatus, ev.RawResponseHeaders = resp.Meta.Status, resp.Meta.Header
		}
		body := withTraceID(resp.Body, ev.TraceID)
		if emit {
			body = withDebug(body, prov, req)
		}
		if err := sink.WriteJSON(200, body); err != nil {
			return attemptResult{started: true}, err
		}
		finish(ev, rendered, resp.Content, resp.Usage)
		return attemptResult{started: true}, nil
	}

	st, err := prov.InvokeStream(ctx, req)
	if err != nil {
		if debug {
			recordUpstreamBody(ev, err)
		}
		return attemptResult{}, err
	}
	defer st.Close()
	if sm, ok := st.(port.StreamMeta); ok && debug {
		m := sm.Meta()
		ev.RawResponseStatus, ev.RawResponseHeaders = m.Status, m.Header
	}
	var raw strings.Builder
	addRaw := func(e []byte) {
		if debug && raw.Len() < maxRawLog {
			raw.Write(e)
		}
	}
	defer func() {
		if debug {
			ev.RawResponse = capRaw(raw.String())
		}
	}()
	// 首个事件到达前仍可重试/降级
	first, err := st.Recv()
	if err != nil {
		if errors.Is(err, io.EOF) {
			err = &port.UpstreamError{Err: errors.New("上游流为空")}
		}
		return attemptResult{}, err
	}
	addRaw(first)
	ev.FirstByteMS = max(1, s.now().Sub(ev.CreatedAt).Milliseconds())
	if err := sink.BeginStream(); err != nil {
		return attemptResult{started: true}, err
	}
	res := attemptResult{started: true}
	if emit { // 流式：在首个事件前先发一个 debug 事件
		b, _ := json.Marshal(map[string]any{"debug": debugInfo(prov, req)})
		if err := sink.WriteEvent(append(append([]byte("data: "), b...), '\n', '\n')); err != nil {
			return res, err
		}
	}
	if err := sink.WriteEvent(withTraceIDEvent(first, ev.TraceID)); err != nil { // traceId 仅附在首个事件上
		return res, err
	}
	for {
		e, err := st.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			finish(ev, rendered, st.Content(), st.Usage())
			if ctx.Err() == nil { // 通知客户端流异常终止
				b, _ := json.Marshal(map[string]any{"error": map[string]any{"message": "upstream stream interrupted", "type": "upstream_error"}})
				_ = sink.WriteEvent(append(append([]byte("data: "), b...), '\n', '\n'))
			}
			return res, err
		}
		addRaw(e)
		if err := sink.WriteEvent(e); err != nil {
			finish(ev, rendered, st.Content(), st.Usage())
			return res, err
		}
	}
	finish(ev, rendered, st.Content(), st.Usage())
	return res, nil
}

// clientRequestJSON 客户端原始请求（method 之外的头与体）；凭证头脱敏。
func clientRequestJSON(in Input) string {
	headers := make(map[string]string, len(in.ClientHeaders))
	for k, v := range in.ClientHeaders {
		if isCredentialHeader(k) {
			v = maskSecret(v)
		}
		headers[k] = v
	}
	clientBody := RedactDataURLs(in.ClientBody) // 媒体 base64 不入日志；x_source_url 原样保留
	var body any = clientBody
	if json.Valid([]byte(clientBody)) { // 合法 JSON 时内嵌为对象，避免转义后难读
		body = json.RawMessage(clientBody)
	}
	b, _ := json.Marshal(map[string]any{"path": in.APIPath, "headers": headers, "body": body})
	return capRaw(string(b))
}

// debugInfo 发给上游的请求参数；凭证相关请求头已脱敏。
func debugInfo(prov port.Provider, req *port.UpstreamRequest) map[string]any {
	headers := maskedHeaders(prov.Headers(req.Credential))
	return map[string]any{"upstream": map[string]any{"base_url": req.BaseURL, "headers": headers, "body": req.Body}}
}

// maskedHeaders 返回请求头副本，凭证相关头已脱敏。
func maskedHeaders(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		if isCredentialHeader(k) {
			v = maskSecret(v)
		}
		out[k] = v
	}
	return out
}

// isCredentialHeader 承载上游凭证的请求头：OpenAI 兼容用 Authorization，Anthropic 用 x-api-key。
func isCredentialHeader(k string) bool {
	return strings.EqualFold(k, "Authorization") || strings.EqualFold(k, "x-api-key")
}

// maskSecret 保留前 6 位与后 4 位，中间以 **** 代替；保留 "Bearer " 前缀；过短则全部脱敏。
func maskSecret(v string) string {
	prefix, tok := "", v
	if strings.HasPrefix(v, "Bearer ") {
		prefix, tok = "Bearer ", v[len("Bearer "):]
	}
	r := []rune(tok)
	if len(r) <= 10 {
		return prefix + "****"
	}
	return prefix + string(r[:6]) + "****" + string(r[len(r)-4:])
}

// withDebug 在上游响应 JSON 顶层追加 debug 字段；响应不是 JSON 对象时原样返回。
func withDebug(body []byte, prov port.Provider, req *port.UpstreamRequest) []byte {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil || m == nil {
		return body
	}
	d, err := json.Marshal(debugInfo(prov, req))
	if err != nil {
		return body
	}
	m["debug"] = d
	out, err := json.Marshal(m)
	if err != nil {
		return body
	}
	return out
}

// withTraceID 在上游响应 JSON 顶层追加 trace_id 字段；响应不是 JSON 对象时原样返回。
func withTraceID(body []byte, traceID string) []byte {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil || m == nil {
		return body
	}
	t, err := json.Marshal(traceID)
	if err != nil {
		return body
	}
	m["trace_id"] = t
	out, err := json.Marshal(m)
	if err != nil {
		return body
	}
	return out
}

// withTraceIDEvent 在 SSE 事件的 data JSON 顶层追加 trace_id；data 不是 JSON 对象（如 [DONE]）时原样返回。
func withTraceIDEvent(ev []byte, traceID string) []byte {
	lines := strings.Split(string(ev), "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(line[len("data:"):])
		if !strings.HasPrefix(payload, "{") {
			return ev
		}
		lines[i] = "data: " + string(withTraceID([]byte(payload), traceID))
		return []byte(strings.Join(lines, "\n"))
	}
	return ev
}

// finish 填充响应内容与 token；上游未返回 usage 时估算并标记。
// maxRawLog 单条日志中原始响应的最大字节数，超出截断。
const maxRawLog = 1 << 20

func capRaw(s string) string {
	if len(s) > maxRawLog {
		return s[:maxRawLog] + "\n…（已截断）"
	}
	return s
}

// recordUpstreamBody 上游返回错误响应体时，一并记为原始响应，便于排查。
func recordUpstreamBody(ev *domain.CallEvent, err error) {
	var ue *port.UpstreamError
	if errors.As(err, &ue) {
		ev.RawResponseStatus, ev.RawResponseHeaders = ue.Status, ue.Header
		if len(ue.Body) > 0 {
			ev.RawResponse = capRaw(string(ue.Body))
		}
	}
}

// applyCost 按实际模型单价计算费用，并把当时生效的单价快照写入事件。
func applyCost(ev *domain.CallEvent, m *domain.Model) {
	if m == nil {
		return
	}
	ev.Price = m.Pricing.Resolve()
	ev.Cost = domain.CalcCost(ev.Price, ev.PromptTokens, ev.CompletionTokens, ev.CachedTokens, ev.CacheWriteTokens)
}

func finish(ev *domain.CallEvent, rendered []domain.PromptMessage, content string, u *port.Usage) {
	ev.Response = content
	if u != nil {
		ev.PromptTokens, ev.CompletionTokens = u.PromptTokens, u.CompletionTokens
		ev.CachedTokens, ev.CacheWriteTokens = u.CachedTokens, u.CacheWriteTokens
		return
	}
	prompt := 0
	for _, m := range rendered {
		prompt += EstimateTokens(m.Content)
	}
	ev.PromptTokens, ev.CompletionTokens, ev.UsageEstimated = prompt, EstimateTokens(content), true
}

func mustHex(n int) string {
	s, err := secret.RandomHex(n)
	if err != nil {
		return "0000"
	}
	return s
}
