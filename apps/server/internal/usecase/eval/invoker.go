package eval

import (
	"context"
	"errors"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/gateway"
	"aione-llm-hub/server/internal/usecase/port"
)

// ChatRequest 一次非流式对话调用（回放与评审共用），不经网关、不写日志与用量。
type ChatRequest struct {
	ModelID         int64
	FallbackModelID *int64
	Params          map[string]any
	Messages        []domain.PromptMessage
	Timeout         time.Duration
	Retries         int // 额外重试次数（仅对可重试错误）
}

// ChatResult 调用结果。
type ChatResult struct {
	Content          string
	PromptTokens     int
	CompletionTokens int
	LatencyMS        int64
	FallbackUsed     bool
}

// Invoker 向上游模型发起调用的端口，便于测试替换。
type Invoker interface {
	Chat(ctx context.Context, req ChatRequest) (*ChatResult, error)
}

// ModelInvoker 基于模型/供应商仓储与 Provider 工厂的 Invoker：首字节前的重试与降级与网关一致。
type ModelInvoker struct {
	models    port.ModelRepository
	providers port.ProviderRepository
	factory   port.ProviderFactory
}

func NewModelInvoker(models port.ModelRepository, providers port.ProviderRepository, factory port.ProviderFactory) *ModelInvoker {
	return &ModelInvoker{models: models, providers: providers, factory: factory}
}

func (m *ModelInvoker) resolve(ctx context.Context, modelID int64) (*domain.ResolvedModel, error) {
	mod, err := m.models.Get(ctx, modelID)
	if err != nil {
		return nil, err
	}
	if mod.Status != domain.StatusActive {
		return nil, errors.New("模型已停用")
	}
	p, err := m.providers.Get(ctx, mod.ProviderID)
	if err != nil {
		return nil, err
	}
	if p.Status != domain.StatusActive {
		return nil, errors.New("供应商已停用")
	}
	return &domain.ResolvedModel{Model: *mod, Provider: *p}, nil
}

func (m *ModelInvoker) Chat(ctx context.Context, req ChatRequest) (*ChatResult, error) {
	ids := []int64{req.ModelID}
	if req.FallbackModelID != nil {
		ids = append(ids, *req.FallbackModelID)
	}
	start := time.Now()
	var lastErr error
	for i, id := range ids {
		tgt, err := m.resolve(ctx, id)
		if err != nil {
			lastErr = err
			continue
		}
		prov, err := m.factory.For(tgt.Provider.Type)
		if err != nil {
			lastErr = err
			continue
		}
		up := &port.UpstreamRequest{
			BaseURL: tgt.Provider.BaseURL, Credential: tgt.Provider.Credential,
			Body:        gateway.BuildUpstreamBody(domain.MergeParams(tgt.Model.DefaultParams, req.Params), tgt.Model.ModelID, req.Messages, false),
			IdleTimeout: req.Timeout,
		}
		for a := 0; a <= req.Retries; a++ {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			resp, err := prov.Invoke(ctx, up)
			if err == nil {
				res := &ChatResult{Content: resp.Content, LatencyMS: time.Since(start).Milliseconds(), FallbackUsed: i > 0}
				if resp.Usage != nil {
					res.PromptTokens, res.CompletionTokens = resp.Usage.PromptTokens, resp.Usage.CompletionTokens
				} else {
					res.PromptTokens = estimateMessages(req.Messages)
					res.CompletionTokens = gateway.EstimateTokens(resp.Content)
				}
				return res, nil
			}
			lastErr = err
			var un *port.UnsupportedError
			if errors.As(err, &un) {
				return nil, err // 协议不支持的字段，降级也无意义
			}
			var ue *port.UpstreamError
			if !errors.As(err, &ue) || !ue.Retryable() {
				break
			}
		}
	}
	return nil, lastErr
}

func estimateMessages(msgs []domain.PromptMessage) int {
	n := 0
	for _, m := range msgs {
		n += gateway.EstimateTokens(m.Content)
	}
	return n
}
