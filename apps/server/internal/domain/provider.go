package domain

import "time"

const (
	ProviderOpenAICompatible = "openai_compatible"
	ProviderAnthropic        = "anthropic"

	StatusActive   = "active"
	StatusDisabled = "disabled"

	TaskTypeChat = "chat"
)

// Provider 上游模型供应商（平台级）。
type Provider struct {
	ID         int64
	Name       string
	Type       string
	BaseURL    string
	Credential string
	Status     string
	CreatedBy  string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Model 供应商下注册的模型（平台级）。
// ModelSceneUsage 模型被某场景「当前生效版本」使用的记录（Fallback 表示作为降级模型）。
type ModelSceneUsage struct {
	ModelID   int64
	SceneID   int64
	VersionID int64
	TaskType  string
	SceneCode string
	SceneName string
	VersionNo int32
	Fallback  bool
}

type Model struct {
	ID            int64
	ProviderID    int64
	Name          string
	ModelID       string
	TaskType      string
	ContextLength int32
	Capabilities  []string
	DefaultParams map[string]any // 模型级默认调用参数，场景版本同名参数优先
	Pricing       Pricing        // 单价（元 / 百万 token）
	Status        string
	CreatedBy     string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// ValidProviderType 判断供应商类型是否受支持。
func ValidProviderType(t string) bool {
	return t == ProviderOpenAICompatible || t == ProviderAnthropic
}
