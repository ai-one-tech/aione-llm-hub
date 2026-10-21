package domain

import "time"

const (
	EntryInvoke = "invoke" // 自有入口
	EntryOpenAI = "openai" // OpenAI 兼容入口

	CallSuccess     = "success"
	CallFailed      = "failed"
	CallInterrupted = "interrupted"
)

// CallEvent 一次网关调用的日志事件，由网关产出、日志 worker 消费。
type CallEvent struct {
	TraceID          string
	EntryType        string
	BizID            string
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
	PromptTokens     int
	CompletionTokens int
	Status           string
	ErrorMsg         string
	FallbackUsed     bool
	UsageEstimated   bool
	Stream           bool
	LatencyMS        int64
	CreatedAt        time.Time
}
