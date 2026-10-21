package domain

import "time"

// CallLogItem 日志列表项（不含输入输出大字段）。
type CallLogItem struct {
	ID               int64
	TraceID          string
	CreatedAt        time.Time
	EntryType        string
	BizID            string
	SceneID          int64
	SceneCode        string
	SceneVersionID   int64
	VersionNo        int32
	ModelID          int64
	Status           string
	PromptTokens     int32
	CompletionTokens int32
	LatencyMS        int64
	FallbackUsed     bool
	UsageEstimated   bool
	Stream           bool
}

// CallLogDetail 日志详情。
type CallLogDetail struct {
	CallLogItem
	ApiKeyID         int64
	InputVars        map[string]any
	RenderedMessages []PromptMessage
	Response         string
	ErrorMsg         string
}

// UsagePoint 趋势中的一天。
type UsagePoint struct {
	Date             string
	CallCount        int64
	FailCount        int64
	PromptTokens     int64
	CompletionTokens int64
	TotalTokens      int64
}

// UsageRankItem 排行项。
type UsageRankItem struct {
	KeyID            int64
	Label            string
	CallCount        int64
	FailCount        int64
	PromptTokens     int64
	CompletionTokens int64
	TotalTokens      int64
}
