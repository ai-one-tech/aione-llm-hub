// Package admin 管理端用例。
package admin

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

var workspaceCodeRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,62}$`)

// WorkspaceUsecase 工作空间管理用例。
type WorkspaceUsecase struct {
	repo port.WorkspaceRepository
}

func NewWorkspaceUsecase(repo port.WorkspaceRepository) *WorkspaceUsecase {
	return &WorkspaceUsecase{repo: repo}
}

func (u *WorkspaceUsecase) List(ctx context.Context) ([]domain.Workspace, error) {
	items, err := u.repo.List(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return items, nil
}

func (u *WorkspaceUsecase) Get(ctx context.Context, id int64) (*domain.Workspace, error) {
	w, err := u.repo.Get(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, apperr.NotFound("工作空间不存在")
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return w, nil
}

func (u *WorkspaceUsecase) Create(ctx context.Context, code, name string) (*domain.Workspace, error) {
	name = strings.TrimSpace(name)
	if !workspaceCodeRe.MatchString(code) {
		return nil, apperr.BadRequest("code 需为 2~63 位小写字母、数字、下划线或连字符，且以字母或数字开头")
	}
	if name == "" {
		return nil, apperr.BadRequest("name 不能为空")
	}
	w, err := u.repo.Create(ctx, code, name, reqctx.Operator(ctx))
	if errors.Is(err, domain.ErrConflict) {
		return nil, apperr.Conflict("工作空间 code 已存在")
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return w, nil
}

func (u *WorkspaceUsecase) Update(ctx context.Context, id int64, name string) (*domain.Workspace, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, apperr.BadRequest("name 不能为空")
	}
	w, err := u.repo.Update(ctx, id, name)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, apperr.NotFound("工作空间不存在")
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return w, nil
}

func (u *WorkspaceUsecase) Delete(ctx context.Context, id int64) error {
	err := u.repo.Delete(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return apperr.NotFound("工作空间不存在")
	}
	if err != nil {
		return apperr.Internal(err)
	}
	return nil
}
