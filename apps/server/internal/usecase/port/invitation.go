package port

import (
	"context"
	"time"

	"aione-llm-hub/server/internal/domain"
)

// InvitationRepository 工作空间邀请与成员角色存储端口（平台级，无 RLS）。
type InvitationRepository interface {
	// Create 新建邀请；同空间同邮箱已有 pending 时返回 domain.ErrConflict。
	Create(ctx context.Context, workspaceID int64, email, role, tokenHash, invitedBy string, expiresAt time.Time) (*domain.Invitation, error)
	ListPending(ctx context.Context, workspaceID int64) ([]domain.Invitation, error)
	Get(ctx context.Context, id, workspaceID int64) (*domain.Invitation, error)
	GetPendingByEmail(ctx context.Context, workspaceID int64, email string) (*domain.Invitation, error)
	GetByTokenHash(ctx context.Context, tokenHash string) (*domain.Invitation, error)
	// Refresh 重置 token / 角色 / 过期时间（重发与重复邀请）。
	Refresh(ctx context.Context, id int64, tokenHash, role, invitedBy string, expiresAt time.Time) (*domain.Invitation, error)
	MarkSent(ctx context.Context, id int64, sendErr string) error
	Revoke(ctx context.Context, id, workspaceID int64) error
	// AcceptExisting 已有账号接受：加入空间并核销邀请；emailToBind 非空时同时给该账号绑定邮箱。
	AcceptExisting(ctx context.Context, inv *domain.Invitation, userID int64, emailToBind string) error
	// AcceptWithNewUser 用邀请邮箱注册新账号：建号、加入空间并核销邀请，同一事务。
	AcceptWithNewUser(ctx context.Context, inv *domain.Invitation, username, displayName, passwordHash string) (*domain.AdminUser, error)

	ListMembers(ctx context.Context, workspaceID int64) ([]domain.WorkspaceMember, error)
	// MemberRole 成员在空间内的角色；非成员返回 domain.ErrNotFound。
	MemberRole(ctx context.Context, workspaceID, userID int64) (string, error)
	RolesByUser(ctx context.Context, userID int64) (map[int64]string, error)
	SetMemberRole(ctx context.Context, workspaceID, userID int64, role string) error
	RemoveMember(ctx context.Context, workspaceID, userID int64) error
}
