package admin

import (
	"context"
	"errors"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/port"
)

// MembershipUsecase 用户与工作空间（N:N）关系管理。超级管理员不依赖关系，天然可访问全部工作空间。
type MembershipUsecase struct {
	repo       port.MembershipRepository
	users      port.AdminUserRepository
	workspaces port.WorkspaceRepository
}

func NewMembershipUsecase(repo port.MembershipRepository, users port.AdminUserRepository, workspaces port.WorkspaceRepository) *MembershipUsecase {
	return &MembershipUsecase{repo: repo, users: users, workspaces: workspaces}
}

// WorkspacesByUser 每个用户拥有的工作空间（按用户 ID 分组）。
func (u *MembershipUsecase) WorkspacesByUser(ctx context.Context) (map[int64][]domain.Workspace, error) {
	items, err := u.repo.List(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	out := map[int64][]domain.Workspace{}
	for _, m := range items {
		out[m.User.ID] = append(out[m.User.ID], m.Workspace)
	}
	return out, nil
}

// MembersByWorkspace 每个工作空间拥有的用户（按工作空间 ID 分组）。
func (u *MembershipUsecase) MembersByWorkspace(ctx context.Context) (map[int64][]domain.AdminUser, error) {
	items, err := u.repo.List(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	out := map[int64][]domain.AdminUser{}
	for _, m := range items {
		out[m.Workspace.ID] = append(out[m.Workspace.ID], m.User)
	}
	return out, nil
}

// ListWorkspaces 返回操作人可见的工作空间：超级管理员为全部，其余为已关联的。
func (u *MembershipUsecase) ListWorkspaces(ctx context.Context, userID int64, isSuper bool) ([]domain.Workspace, error) {
	var (
		items []domain.Workspace
		err   error
	)
	if isSuper {
		items, err = u.workspaces.List(ctx)
	} else {
		items, err = u.repo.ListWorkspacesByUser(ctx, userID)
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return items, nil
}

// CanAccess 操作人能否访问指定工作空间。
func (u *MembershipUsecase) CanAccess(ctx context.Context, userID int64, isSuper bool, workspaceID int64) (bool, error) {
	if isSuper {
		return true, nil
	}
	ok, err := u.repo.IsMember(ctx, workspaceID, userID)
	if err != nil {
		return false, apperr.Internal(err)
	}
	return ok, nil
}

// SetWorkspaceMembers 整体替换工作空间的成员；超级管理员无需关联，传入将被拒绝。
func (u *MembershipUsecase) SetWorkspaceMembers(ctx context.Context, workspaceID int64, userIDs []int64) error {
	if _, err := u.workspaces.Get(ctx, workspaceID); err != nil {
		return wsErr(err)
	}
	ids := dedup(userIDs)
	for _, id := range ids {
		user, err := u.users.Get(ctx, id)
		if err != nil {
			return userErr(err)
		}
		if user.IsSuper {
			return apperr.BadRequest("超级管理员拥有全部工作空间，无需关联")
		}
	}
	if err := u.repo.SetWorkspaceMembers(ctx, workspaceID, ids); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

// SetUserWorkspaces 整体替换用户可访问的工作空间；超级管理员无需关联，将被拒绝。
func (u *MembershipUsecase) SetUserWorkspaces(ctx context.Context, userID int64, workspaceIDs []int64) error {
	user, err := u.users.Get(ctx, userID)
	if err != nil {
		return userErr(err)
	}
	if user.IsSuper {
		return apperr.BadRequest("超级管理员拥有全部工作空间，无需关联")
	}
	ids := dedup(workspaceIDs)
	for _, id := range ids {
		if _, err := u.workspaces.Get(ctx, id); err != nil {
			return wsErr(err)
		}
	}
	if err := u.repo.SetUserWorkspaces(ctx, userID, ids); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

func wsErr(err error) error {
	if errors.Is(err, domain.ErrNotFound) {
		return apperr.NotFound("工作空间不存在")
	}
	return apperr.Internal(err)
}

func dedup(ids []int64) []int64 {
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out
}
