// Package admin 管理端用例。
package admin

import (
	"context"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

// WorkspaceUsecase 工作空间管理用例。
type WorkspaceUsecase struct {
	repo port.WorkspaceRepository
}

func NewWorkspaceUsecase(repo port.WorkspaceRepository) *WorkspaceUsecase {
	return &WorkspaceUsecase{repo: repo}
}

func (u *WorkspaceUsecase) List(ctx context.Context) ([]domain.Workspace, error) {
	return u.repo.List(ctx)
}
