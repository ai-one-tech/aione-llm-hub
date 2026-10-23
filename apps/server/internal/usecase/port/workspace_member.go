package port

import (
	"context"

	"aione-llm-hub/server/internal/domain"
)

// MembershipRepository 用户与工作空间多对多关系存储端口（平台级，无 RLS）。
type MembershipRepository interface {
	// List 返回全部有效关联（工作空间与用户均未删除）。
	List(ctx context.Context) ([]domain.Membership, error)
	ListWorkspacesByUser(ctx context.Context, userID int64) ([]domain.Workspace, error)
	IsMember(ctx context.Context, workspaceID, userID int64) (bool, error)
	// SetWorkspaceMembers 整体替换某工作空间的成员。
	SetWorkspaceMembers(ctx context.Context, workspaceID int64, userIDs []int64) error
	// SetUserWorkspaces 整体替换某用户可访问的工作空间。
	SetUserWorkspaces(ctx context.Context, userID int64, workspaceIDs []int64) error
}
