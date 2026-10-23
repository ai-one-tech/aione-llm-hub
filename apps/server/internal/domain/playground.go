package domain

import (
	"encoding/json"
	"time"
)

const (
	PlaygroundModeForm = "form"
	PlaygroundModeJSON = "json"
	PlaygroundModeText = "text"
)

// PlaygroundSession 场景测试会话：按创建人（CreatedBy）私有。
// 只保存 ApiKeyID，明文 Key 绝不入库。
type PlaygroundSession struct {
	ID          int64
	WorkspaceID int64
	CreatedBy   string
	Title       string
	ApiKeyID    int64
	SceneCode   string
	InputMode   string
	Options     map[string]any // {stream, debug}
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// PlaygroundMessage 会话中的一条消息；用户输入与调用结果各一条。
type PlaygroundMessage struct {
	ID               int64
	SessionID        int64
	Role             string // user / assistant
	Content          string
	Status           string // success / failed / interrupted
	ErrorMsg         string
	TraceID          string
	BizID            string
	LatencyMS        int64
	FirstTokenMS     int64
	PromptTokens     int32
	CompletionTokens int32
	Debug            json.RawMessage // debug=true 时网关回显的上游请求，可为空
	RawResponse      string          // debug=true 时收到的上游原始响应（非流式为响应体，流式为逐事件拼接），超限截断
	CreatedAt        time.Time
}
