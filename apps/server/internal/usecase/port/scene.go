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
	Update(ctx context.Context, id int64, code, name, description string) (*domain.Scene, error)
	Delete(ctx context.Context, id int64) error

	// CreateVersion 在 Scene 行锁内分配递增版本号并写入。expectLatestID 非空时作乐观锁：
	// 当前最新版本 ID 与之不符（0 表示期望尚无版本）返回 domain.ErrConflict。
	CreateVersion(ctx context.Context, sceneID int64, v *domain.SceneVersion, expectLatestID *int64) (*domain.SceneVersion, error)
	// UpdateVersion 原地覆盖版本配置（不新增版本、版本号不变）。
	UpdateVersion(ctx context.Context, sceneID, versionID int64, v *domain.SceneVersion) (*domain.SceneVersion, error)
	ListVersions(ctx context.Context, sceneID int64) ([]domain.SceneVersion, error)
	GetVersion(ctx context.Context, sceneID, versionID int64) (*domain.SceneVersion, error)
	ArchiveVersion(ctx context.Context, sceneID, versionID int64) error
	// Activate 切换生效版本，并在同一事务内追加一条切换事件；目标已是生效版本时不做任何事。
	Activate(ctx context.Context, sceneID, versionID int64, operator string) error
	ListActivations(ctx context.Context, sceneID int64) ([]domain.SceneActivation, error)

	// LoadRuntime 按工作空间与 sceneCode 加载生效版本及解析后的模型（网关使用）。
	LoadRuntime(ctx context.Context, workspaceID int64, sceneCode string) (*domain.SceneRuntime, error)
	// LoadVersionRuntime 同 LoadRuntime，但取指定版本号（未归档）而非生效版本；版本不存在返回 ErrNotFound。
	LoadVersionRuntime(ctx context.Context, workspaceID int64, sceneCode string, versionNo int32) (*domain.SceneRuntime, error)
	// ListInfos 返回工作空间内已有生效版本的场景信息（描述与生效版本的变量定义，/v1/models 使用）。
	ListInfos(ctx context.Context, workspaceID int64) ([]domain.SceneInfo, error)
	// GetModelStatus 返回模型及供应商是否均为启用（新建版本校验）。
	ModelUsable(ctx context.Context, modelID int64) (bool, error)
}

// SceneLoader 网关读取生效版本的入口（通常为带缓存的实现）。
type SceneLoader interface {
	Load(ctx context.Context, workspaceID int64, sceneCode string) (*domain.SceneRuntime, error)
	// LoadVersion 取指定版本号的版本（sceneCode@vN 调用）；版本可被原地修改，故不缓存。
	LoadVersion(ctx context.Context, workspaceID int64, sceneCode string, versionNo int32) (*domain.SceneRuntime, error)
}

// SceneInvalidator 使 Scene 缓存失效（切换生效版本、归档、删除、模型/供应商变更时调用）。
type SceneInvalidator interface {
	Invalidate(workspaceID int64, sceneCode string)
	InvalidateAll()
}
