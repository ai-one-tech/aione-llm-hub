package domain

import "time"

const (
	EntryInvoke = "invoke" // 自有入口
	EntryOpenAI = "openai" // OpenAI 兼容入口

	SourceAPI        = "api"        // 真实业务调用
	SourcePlayground = "playground" // 管理端「场景测试」调用

	CallSuccess     = "success"
	CallFailed      = "failed"
	CallInterrupted = "interrupted"
)

// CallEvent 一次网关调用的日志事件，由网关产出、日志 worker 消费。
type CallEvent struct {
	TraceID          string
	EntryType        string
	APIPath          string
	BizID            string
	Source           string // 调用来源：api / playground
	WorkspaceID      int64
	ApiKeyID         int64
	SceneID          int64
	SceneCode        string
	SceneVersionID   int64
	VersionNo        int32
	ModelID          int64
	InputVars        map[string]any
	RenderedMessages []PromptMessage
	Response         string
	ClientRequest    string // 客户端原始请求（头+体，凭证脱敏），仅 debug
	RawRequest       string // 发给上游的请求体（JSON，不含凭证）
	RawResponse      string // 上游原始响应：非流式为响应体，流式为拼接的 SSE 事件

	RawRequestPath     string            // 发往上游的请求地址（完整 URL）
	RawRequestHeaders  map[string]string // 发往上游的请求头，凭证已脱敏
	RawResponseStatus  int               // 上游响应状态码
	RawResponseHeaders map[string]string // 上游响应头

	PromptTokens     int
	CompletionTokens int
	Status           string
	ErrorMsg         string
	FallbackUsed     bool
	UsageEstimated   bool
	Stream           bool
	FirstByteMS      int64 // 流式首字延迟（毫秒），仅用于实时指标，不入库
	LatencyMS        int64
	CreatedAt        time.Time
}
