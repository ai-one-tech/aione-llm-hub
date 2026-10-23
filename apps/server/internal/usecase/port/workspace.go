// Package port 定义用例层依赖的端口接口，由外层适配器实现。
package port

import (
	"context"

	"aione-llm-hub/server/internal/domain"
)

// WorkspaceRepository 工作空间存储端口（平台级，无 RLS）。
type WorkspaceRepository interface {
	List(ctx context.Context) ([]domain.Workspace, error)
	Get(ctx context.Context, id int64) (*domain.Workspace, error)
	Create(ctx context.Context, code, name, createdBy string) (*domain.Workspace, error)
	Update(ctx context.Context, id int64, name string) (*domain.Workspace, error)
	Delete(ctx context.Context, id int64) error
}
