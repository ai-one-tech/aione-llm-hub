package port

import (
	"context"
	"errors"
	"fmt"
	"time"

	"aione-llm-hub/server/internal/domain"
)

// Usage 上游返回的 token 用量。
type Usage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	CachedTokens     int // 缓存命中（含在 PromptTokens 内）
	CacheWriteTokens int // 缓存创建（含在 PromptTokens 内）
}

// ProtocolResponses 上游使用 OpenAI Responses 协议（/responses）；空值为 chat/completions。
const ProtocolResponses = "responses"

// UpstreamRequest 请求体格式由 Protocol 决定：空为 OpenAI chat 格式，ProtocolResponses 为 Responses 格式。
type UpstreamRequest struct {
	Protocol    string
	BaseURL     string
	Credential  string
	Body        map[string]any
	IdleTimeout time.Duration // 非流式为整体超时；流式为相邻 chunk 空闲超时
}

// UpstreamResponse 非流式响应：Body 为 OpenAI chat completion JSON。
type UpstreamResponse struct {
	Body    []byte
	Usage   *Usage
	Content string
	Meta    ResponseMeta
}

// ResponseMeta 上游响应的状态码与响应头（多值以 ", " 连接，已剔除 Set-Cookie）。
type ResponseMeta struct {
	Status int
	Header map[string]string
}

// StreamMeta 流式响应可选实现：返回上游响应的状态码与响应头。
type StreamMeta interface{ Meta() ResponseMeta }

// RequestURLer Provider 可选实现：返回调用上游时实际请求的完整 URL。
type RequestURLer interface{ RequestURL(baseURL string) string }

// ResponsesURLer Provider 可选实现：返回调用上游 Responses 协议时实际请求的完整 URL。
type ResponsesURLer interface{ ResponsesURL(baseURL string) string }

// UpstreamStream 流式响应。Recv 返回一个完整的 SSE 事件（含结尾空行），结束时返回 io.EOF。
type UpstreamStream interface {
	Recv() ([]byte, error)
	Usage() *Usage
	Content() string
	Close() error
}

// Provider 屏蔽各供应商协议差异，对内统一为 OpenAI 格式。
type Provider interface {
	Invoke(ctx context.Context, req *UpstreamRequest) (*UpstreamResponse, error)
	InvokeStream(ctx context.Context, req *UpstreamRequest) (UpstreamStream, error)
	// Headers 返回调用该上游时发送的请求头（含凭证明文，仅供内部使用，对外展示前须脱敏）。
	Headers(credential string) map[string]string
}

// Embedder Provider 可选实现：embeddings 透传。请求体与响应字节原样转发，Usage 仅旁路解析。
type Embedder interface {
	Embed(ctx context.Context, req *UpstreamRequest) (*UpstreamResponse, error)
	// EmbeddingsURL 返回调用上游 embeddings 时实际请求的完整 URL。
	EmbeddingsURL(baseURL string) string
}

// ProviderFactory 按供应商类型返回实现。
type ProviderFactory interface {
	For(providerType string) (Provider, error)
}

// RemoteModel 上游 /models 返回的模型条目。
type RemoteModel struct {
	ID   string
	Name string
}

// ModelLister 拉取供应商上游的模型清单。
type ModelLister interface {
	ListModels(ctx context.Context, providerType, baseURL, credential string) ([]RemoteModel, error)
}

// CallRecorder 记录调用日志事件，必须非阻塞。
type CallRecorder interface {
	Record(ev *domain.CallEvent)
}

// UpstreamError 上游调用失败。Status 为 0 表示网络层错误。
type UpstreamError struct {
	Status int
	Header map[string]string
	Body   []byte
	Err    error
}

func (e *UpstreamError) Error() string {
	b := e.Body
	if len(b) > 300 {
		b = b[:300]
	}
	return fmt.Sprintf("上游错误 status=%d err=%v body=%s", e.Status, e.Err, b)
}

func (e *UpstreamError) Unwrap() error { return e.Err }

// Retryable 网络错误、429、5xx 可重试；其余 4xx 不重试但仍可降级。
func (e *UpstreamError) Retryable() bool {
	return e.Status == 0 || e.Status == 429 || e.Status >= 500
}

// UnsupportedError 请求包含当前供应商协议不支持的字段，应返回 400 且不降级。
type UnsupportedError struct{ Field string }

func (e *UnsupportedError) Error() string { return "当前供应商类型不支持字段: " + e.Field }

var ErrIdleTimeout = errors.New("上游响应超时")
