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
type Model struct {
	ID            int64
	ProviderID    int64
	Name          string
	ModelID       string
	TaskType      string
	ContextLength int32
	Capabilities  []string
	Status        string
	CreatedBy     string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// ValidProviderType 判断供应商类型是否受支持。
func ValidProviderType(t string) bool {
	return t == ProviderOpenAICompatible || t == ProviderAnthropic
}
