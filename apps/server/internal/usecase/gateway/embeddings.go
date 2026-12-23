package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/port"
)

// EmbeddingInput 一次 embeddings 透传调用的入参。
type EmbeddingInput struct {
	Key       *domain.ApiKey
	SceneCode string
	// Body 客户端请求体的全部字段；除 model 被替换为上游模型名外原样透传（Scene 模板与调用参数不参与）。
	Body          map[string]any
	BizID         string
	Source        string
	APIPath       string
	ClientIP      string
	ClientHeaders map[string]string
	ClientBody    string
	LogDebug      bool // 为 true 时额外记录上游原始响应（向量体积大，默认不记）
}

// Embeddings 透传 embeddings 请求：鉴权白名单 → Scene 取模型 → 原样转发（重试/降级）→ 记录。
// 请求上下文（客户端请求头/体、发往上游的请求）始终记录，上游响应体仅 debug 时记录。
func (s *Service) Embeddings(ctx context.Context, in EmbeddingInput, sink Sink) (err error) {
	start := s.now()
	ev := &domain.CallEvent{
		TraceID: "tr_" + mustHex(12), EntryType: domain.EntryOpenAI, APIPath: in.APIPath, BizID: in.BizID, Source: sourceOf(in.Source), ClientIP: in.ClientIP, WorkspaceID: in.Key.WorkspaceID,
		ApiKeyID: in.Key.ID, SceneCode: in.SceneCode, CreatedAt: start,
	}
	sink.SetHeader("X-Trace-Id", ev.TraceID)
	ev.ClientRequest = clientRequestJSON(Input{APIPath: in.APIPath, ClientHeaders: in.ClientHeaders, ClientBody: in.ClientBody})

	rt, code, err := s.loadScene(ctx, in.Key, in.SceneCode)
	if err != nil {
		return err
	}
	ev.SceneCode = code
	if rt.Scene.TaskType != domain.SceneTaskEmbedding {
		return apperr.BadRequest("场景 " + code + " 不是嵌入场景，请使用 /v1/chat/completions 等推理端点")
	}
	ev.SceneID, ev.SceneVersionID, ev.VersionNo, ev.ModelID = rt.Scene.ID, rt.Version.ID, rt.Version.VersionNo, rt.Primary.Model.ID

	inputText := embeddingInputText(in.Body["input"])
	ev.RenderedMessages = []domain.PromptMessage{{Role: "user", Content: capRaw(inputText)}}
	curModel := &rt.Primary.Model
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

	targets := []*domain.ResolvedModel{&rt.Primary}
	if rt.Fallback != nil {
		targets = append(targets, rt.Fallback)
	}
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
		emb, ok := prov.(port.Embedder)
		if !ok {
			return apperr.BadRequest("当前供应商类型不支持 embeddings")
		}
		body := make(map[string]any, len(in.Body))
		for k, v := range in.Body {
			body[k] = v
		}
		body["model"] = tgt.Model.ModelID
		req := &port.UpstreamRequest{BaseURL: tgt.Provider.BaseURL, Credential: tgt.Provider.Credential, Body: body, IdleTimeout: timeout}

		rb, _ := json.Marshal(body)
		ev.RawRequest, ev.RawResponse = capRaw(string(rb)), ""
		ev.RawResponseStatus, ev.RawResponseHeaders = 0, nil
		ev.RawRequestPath = emb.EmbeddingsURL(req.BaseURL)
		ev.RawRequestHeaders = maskedHeaders(prov.Headers(req.Credential))

		for a := 0; a < attempts; a++ {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			var resp *port.UpstreamResponse
			resp, lastErr = emb.Embed(ctx, req)
			if lastErr == nil {
				ev.RawResponseStatus, ev.RawResponseHeaders = resp.Meta.Status, resp.Meta.Header
				if in.LogDebug {
					ev.RawResponse = capRaw(string(resp.Body))
				}
				if err := sink.WriteJSON(200, resp.Body); err != nil {
					return err
				}
				if u := resp.Usage; u != nil {
					ev.PromptTokens = u.PromptTokens
					if ev.PromptTokens == 0 {
						ev.PromptTokens = u.TotalTokens
					}
				} else {
					ev.PromptTokens, ev.UsageEstimated = EstimateTokens(inputText), true
				}
				return nil
			}
			recordUpstreamBody(ev, lastErr)
			var ue *port.UpstreamError
			if !errors.As(lastErr, &ue) || !ue.Retryable() {
				break
			}
		}
	}
	return upstreamFailure(lastErr)
}

// embeddingInputText 把 input（字符串 / 字符串数组 / token 数组）转为日志与估算用文本。
func embeddingInputText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}
