package port

import (
	"context"

	"aione-llm-hub/server/internal/domain"
)

// SceneRepository Scene 与版本存储端口。除 LoadRuntime 外，工作空间取自 ctx（reqctx）。
type SceneRepository interface {
	List(ctx context.Context) ([]domain.Scene, error)
	Get(ctx context.Context, id int64) (*domain.Scene, error)
	Create(ctx context.Context, s *domain.Scene) (*domain.Scene, error)
	Update(ctx context.Context, id int64, name, description string) (*domain.Scene, error)
	Delete(ctx context.Context, id int64) error

	// CreateVersion 在 Scene 行锁内分配递增版本号并写入。
	CreateVersion(ctx context.Context, sceneID int64, v *domain.SceneVersion) (*domain.SceneVersion, error)
	ListVersions(ctx context.Context, sceneID int64) ([]domain.SceneVersion, error)
	GetVersion(ctx context.Context, sceneID, versionID int64) (*domain.SceneVersion, error)
	ArchiveVersion(ctx context.Context, sceneID, versionID int64) error
	Activate(ctx context.Context, sceneID, versionID int64, operator string) error

	// LoadRuntime 按工作空间与 sceneCode 加载生效版本及解析后的模型（网关使用）。
	LoadRuntime(ctx context.Context, workspaceID int64, sceneCode string) (*domain.SceneRuntime, error)
	// ListCodes 返回工作空间内已有生效版本的 sceneCode（/v1/models 使用）。
	ListCodes(ctx context.Context, workspaceID int64) ([]string, error)
	// GetModelStatus 返回模型及供应商是否均为启用（新建版本校验）。
	ModelUsable(ctx context.Context, modelID int64) (bool, error)
}

// SceneLoader 网关读取生效版本的入口（通常为带缓存的实现）。
type SceneLoader interface {
	Load(ctx context.Context, workspaceID int64, sceneCode string) (*domain.SceneRuntime, error)
}

// SceneInvalidator 使 Scene 缓存失效（切换生效版本、归档、删除、模型/供应商变更时调用）。
type SceneInvalidator interface {
	Invalidate(workspaceID int64, sceneCode string)
	InvalidateAll()
}
