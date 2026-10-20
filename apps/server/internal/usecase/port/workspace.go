// Package port 定义用例层依赖的端口接口，由外层适配器实现。
package port

import (
	"context"

	"aione-llm-hub/server/internal/domain"
)

// WorkspaceRepository 工作空间存储端口。
type WorkspaceRepository interface {
	List(ctx context.Context) ([]domain.Workspace, error)
}
