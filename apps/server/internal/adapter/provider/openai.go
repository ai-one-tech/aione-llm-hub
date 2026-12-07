package provider

import (
	"context"
	"encoding/json"
	"io"
	"strings"

	"aione-llm-hub/server/internal/usecase/port"
)

// OpenAICompat OpenAI 兼容上游：请求体与响应字节原样透传，仅旁路解析 usage 与内容。
type OpenAICompat struct{}

type oaiUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
	// 缓存命中 / 创建：OpenAI 兼容在 prompt_tokens_details，部分厂商在顶层或 input_tokens_details
	PromptTokensDetails struct {
		CachedTokens        int `json:"cached_tokens"`
		CacheCreationTokens int `json:"cache_creation_tokens"`
	} `json:"prompt_tokens_details"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
}

type oaiChunk struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage *oaiUsage `json:"usage"`
}

func (u *oaiUsage) toPort() *port.Usage {
	if u == nil {
		return nil
	}
	total := u.TotalTokens
	if total == 0 {
		total = u.PromptTokens + u.CompletionTokens
	}
	if total == 0 {
		return nil // 部分上游在中间 chunk 返回全 0 的 usage，视为未提供
	}
	write := u.CacheCreationInputTokens
	if write == 0 {
		write = u.PromptTokensDetails.CacheCreationTokens
	}
	return &port.Usage{PromptTokens: u.PromptTokens, CompletionTokens: u.CompletionTokens, TotalTokens: total,
		CachedTokens: u.PromptTokensDetails.CachedTokens, CacheWriteTokens: write}
}

func openAIHeaders(cred string) map[string]string {
	h := map[string]string{}
	if cred != "" {
		h["Authorization"] = "Bearer " + cred // 替换为供应商凭证，不转发调用方的 Authorization
	}
	return h
}

func openAIURL(base string) string { return trimBase(base) + "/chat/completions" }

func responsesURL(base string) string { return trimBase(base) + "/responses" }

// upstreamURL 按请求协议选择上游路径。
func upstreamURL(req *port.UpstreamRequest) string {
	if req.Protocol == port.ProtocolResponses {
		return responsesURL(req.BaseURL)
	}
	return openAIURL(req.BaseURL)
}

func (OpenAICompat) RequestURL(base string) string { return openAIURL(base) }

func (OpenAICompat) ResponsesURL(base string) string { return responsesURL(base) }

func (OpenAICompat) Headers(cred string) map[string]string {
	h := openAIHeaders(cred)
	h["Content-Type"] = "application/json"
	return h
}

func (OpenAICompat) Invoke(ctx context.Context, req *port.UpstreamRequest) (*port.UpstreamResponse, error) {
	b, meta, err := postJSON(ctx, upstreamURL(req), openAIHeaders(req.Credential), req.Body, req.IdleTimeout)
	if err != nil {
		return nil, err
	}
	out := &port.UpstreamResponse{Body: b, Meta: meta}
	if req.Protocol == port.ProtocolResponses {
		var r respObject
		if json.Unmarshal(b, &r) == nil {
			out.Usage, out.Content = r.Usage.toPort(), r.text()
		}
		return out, nil
	}
	var c oaiChunk
	if json.Unmarshal(b, &c) == nil {
		out.Usage = c.Usage.toPort()
		if len(c.Choices) > 0 {
			out.Content = c.Choices[0].Message.Content
		}
	}
	return out, nil
}

func (OpenAICompat) EmbeddingsURL(base string) string { return trimBase(base) + "/embeddings" }

// Embed 透传 embeddings 请求；响应体原样返回，仅旁路解析 usage。
func (o OpenAICompat) Embed(ctx context.Context, req *port.UpstreamRequest) (*port.UpstreamResponse, error) {
	b, meta, err := postJSON(ctx, o.EmbeddingsURL(req.BaseURL), openAIHeaders(req.Credential), req.Body, req.IdleTimeout)
	if err != nil {
		return nil, err
	}
	out := &port.UpstreamResponse{Body: b, Meta: meta}
	var c struct {
		Usage *oaiUsage `json:"usage"`
	}
	if json.Unmarshal(b, &c) == nil {
		out.Usage = c.Usage.toPort()
	}
	return out, nil
}

var _ port.Embedder = OpenAICompat{}

type openAIStream struct {
	responses bool // Responses 协议事件
	core      *streamCore
	usage     *port.Usage
	content   strings.Builder
}

func (OpenAICompat) InvokeStream(ctx context.Context, req *port.UpstreamRequest) (port.UpstreamStream, error) {
	core, err := openStream(ctx, upstreamURL(req), openAIHeaders(req.Credential), req.Body, req.IdleTimeout)
	if err != nil {
		return nil, err
	}
	return &openAIStream{core: core, responses: req.Protocol == port.ProtocolResponses}, nil
}

func (s *openAIStream) Recv() ([]byte, error) {
	ev, err := s.core.next()
	if err != nil {
		return nil, err
	}
	s.observe(ev)
	return ev, nil // 原样转发
}

// observe 旁路解析，失败不影响转发。
func (s *openAIStream) observe(ev []byte) {
	_, data := parseEvent(ev)
	if len(data) == 0 || string(data) == "[DONE]" {
		return
	}
	if s.responses {
		s.observeResponses(data)
		return
	}
	var c oaiChunk
	if json.Unmarshal(data, &c) != nil {
		return
	}
	if u := c.Usage.toPort(); u != nil {
		s.usage = u
	}
	if len(c.Choices) > 0 {
		s.content.WriteString(c.Choices[0].Delta.Content)
	}
}

func (s *openAIStream) Meta() port.ResponseMeta { return s.core.meta }
func (s *openAIStream) Usage() *port.Usage      { return s.usage }
func (s *openAIStream) Content() string         { return s.content.String() }
func (s *openAIStream) Close() error            { s.core.close(); return nil }

var _ io.Closer = (*openAIStream)(nil)
