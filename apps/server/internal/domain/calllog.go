package domain

import "time"

// CallLogItem 日志列表项（不含输入输出大字段）。
type CallLogItem struct {
	ID               int64
	ApiKeyID         int64
	ApiKeyName       string // Key 备注
	ApiKeyValue      string // 完整 Key，仅供 adapter 脱敏后输出
	TraceID          string
	CreatedAt        time.Time
	EntryType        string
	BizID            string
	Source           string // 调用来源：api / playground
	ClientIP         string // 请求方来源 IP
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
	Cost             float64 // 费用（元），写入时按当时单价固化
}

// CallLogDetail 日志详情。
type CallLogDetail struct {
	CallLogItem
	APIPath          string
	SceneName        string // 场景中文名
	InputVars        map[string]any
	Images           []ImageRef
	RenderedMessages []PromptMessage
	Response         string
	ClientRequest    string
	RawRequest       string
	RawResponse      string
	ErrorMsg         string
	CachedTokens     int32
	CacheWriteTokens int32
	Price            ResolvedPrice // 调用当时的单价快照

	RawRequestPath     string
	RawRequestHeaders  map[string]string
	RawResponseStatus  int
	RawResponseHeaders map[string]string
}

// UsagePoint 趋势中的一天。
type UsagePoint struct {
	Date             string
	CallCount        int64
	FailCount        int64
	PromptTokens     int64
	CompletionTokens int64
	TotalTokens      int64
	Cost             float64
}

// UsageRankItem 排行项。
type UsageRankItem struct {
	KeyID            int64
	Label            string
	KeyText          string // 非数值维度（来源 IP）的分组键
	Desc             string // 中文描述（Scene 名称 / 模型供应商 等）
	CallCount        int64
	FailCount        int64
	PromptTokens     int64
	CompletionTokens int64
	TotalTokens      int64
	Cost             float64
}
