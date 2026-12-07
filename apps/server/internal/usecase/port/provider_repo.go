package port

import (
	"context"

	"aione-llm-hub/server/internal/domain"
)

// ProviderRepository 供应商存储端口（平台级）。
type ProviderRepository interface {
	List(ctx context.Context) ([]domain.Provider, error)
	Get(ctx context.Context, id int64) (*domain.Provider, error)
	Create(ctx context.Context, p *domain.Provider) (*domain.Provider, error)
	// Update 修改名称、地址；credential 为空串表示不修改。
	Update(ctx context.Context, id int64, name, baseURL, credential string) (*domain.Provider, error)
	SetStatus(ctx context.Context, id int64, status string) error
	// Delete 连同供应商下的模型一并删除。
	Delete(ctx context.Context, id int64) error
	// CountSceneRefs 引用该供应商模型的场景数。
	CountSceneRefs(ctx context.Context, id int64) (int64, error)
}

// ModelRepository 模型存储端口（平台级）。
type ModelRepository interface {
	List(ctx context.Context, providerID *int64) ([]domain.Model, error)
	Get(ctx context.Context, id int64) (*domain.Model, error)
	Create(ctx context.Context, m *domain.Model) (*domain.Model, error)
	Update(ctx context.Context, id int64, name string, contextLength int32, capabilities []string, defaultParams map[string]any, pricing domain.Pricing) (*domain.Model, error)
	SetStatus(ctx context.Context, id int64, status string) error
	Delete(ctx context.Context, id int64) error
	// IsReferenced 模型是否被 Scene 版本引用（引用则只能停用）。
	IsReferenced(ctx context.Context, id int64) (bool, error)
	// SetStatusBatch 批量启停当前工作空间内的模型。
	SetStatusBatch(ctx context.Context, ids []int64, status string) error
	// ActiveSceneUsage 查询模型被场景当前生效版本（未归档）使用的情况。
	ActiveSceneUsage(ctx context.Context, ids []int64) ([]domain.ModelSceneUsage, error)
}
