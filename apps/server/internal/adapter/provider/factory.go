package provider

import (
	"fmt"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

// Factory 按供应商类型返回 Provider 实现。
type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (Factory) For(providerType string) (port.Provider, error) {
	switch providerType {
	case domain.ProviderOpenAICompatible:
		return OpenAICompat{}, nil
	case domain.ProviderAnthropic:
		return Anthropic{}, nil
	}
	return nil, fmt.Errorf("不支持的供应商类型: %s", providerType)
}
