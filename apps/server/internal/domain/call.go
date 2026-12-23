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

// ImageRef 调用日志中的多媒体引用（图片、音频、视频、文件）：只记录原始地址与类型、大小，不保存 base64 内容。
// 沿用 ImageRef 名称与日志里的 images 键，兼容已落库的历史日志。
type ImageRef struct {
	Type   string `json:"type,omitempty"`    // 内容片段类型：image_url / input_audio / file 等
	Source string `json:"source,omitempty"`  // 媒体原始 http(s) 地址（调用方经 x_source_url 提供，或 url 本身即 http 地址）
	Mime   string `json:"mime,omitempty"`    // data URL 的 mime，或 input_audio 的 audio/<format>
	Bytes  int    `json:"bytes,omitempty"`   // base64 内容的字符长度
	Name   string `json:"name,omitempty"`    // 文件名（file / input_file）
	FileID string `json:"file_id,omitempty"` // 上游文件 ID（file / input_file）
}

// CallEvent 一次网关调用的日志事件，由网关产出、日志 worker 消费。
type CallEvent struct {
	TraceID          string
	EntryType        string
	APIPath          string
	BizID            string
	Source           string // 调用来源：api / playground
	WorkspaceID      int64
	ApiKeyID         int64
	ClientIP         string // 请求方来源 IP
	SceneID          int64
	SceneCode        string
	SceneVersionID   int64
	VersionNo        int32
	ModelID          int64
	InputVars        map[string]any
	ImageRefs        []ImageRef // 本次调用附带的多媒体引用（不含 base64）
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
	CachedTokens     int           // 缓存命中（含在 PromptTokens 内）
	CacheWriteTokens int           // 缓存创建（含在 PromptTokens 内）
	Cost             float64       // 费用（元）
	Price            ResolvedPrice // 调用当时的单价快照
	Status           string
	ErrorMsg         string
	FallbackUsed     bool
	UsageEstimated   bool
	Stream           bool
	FirstByteMS      int64 // 流式首字延迟（毫秒），仅用于实时指标，不入库
	LatencyMS        int64
	CreatedAt        time.Time
}
