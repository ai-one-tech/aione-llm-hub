package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

type invitationRepository struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
}

// NewInvitationRepository 创建工作空间邀请与成员角色仓储。
func NewInvitationRepository(pool *pgxpool.Pool) port.InvitationRepository {
	return &invitationRepository{pool: pool, q: sqlc.New(pool)}
}

func toInvitation(r sqlc.WorkspaceInvitation) domain.Invitation {
	return domain.Invitation{
		ID: r.ID, WorkspaceID: r.WorkspaceID, Email: r.Email, Role: r.Role, Status: r.Status, InvitedBy: r.InvitedBy,
		ExpiresAt: r.ExpiresAt, LastSentAt: tsPtr(r.LastSentAt), LastSendError: r.LastSendError, CreatedAt: r.CreatedAt,
	}
}

func oneInvitation(row sqlc.WorkspaceInvitation, err error) (*domain.Invitation, error) {
	if err != nil {
		return nil, mapErr(err)
	}
	i := toInvitation(row)
	return &i, nil
}

func (r *invitationRepository) Create(ctx context.Context, workspaceID int64, email, role, tokenHash, invitedBy string, expiresAt time.Time) (*domain.Invitation, error) {
	var out *domain.Invitation
	err := r.inTx(ctx, func(q *sqlc.Queries) error {
		row, err := q.CreateInvitation(ctx, sqlc.CreateInvitationParams{
			WorkspaceID: workspaceID, Email: email, Role: role, TokenHash: tokenHash, InvitedBy: invitedBy, ExpiresAt: expiresAt,
		})
		if err != nil {
			return err
		}
		i := toInvitation(row)
		out = &i
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionInvitationCreate, TargetType: "invitation", TargetID: idStr(row.ID), TargetName: email, WorkspaceID: workspaceID,
			Summary: "邀请 " + email + " 加入工作空间", Detail: map[string]any{"role": role, "expiresAt": expiresAt},
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *invitationRepository) ListPending(ctx context.Context, workspaceID int64) ([]domain.Invitation, error) {
	rows, err := r.q.ListPendingInvitations(ctx, workspaceID)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Invitation, 0, len(rows))
	for _, row := range rows {
		out = append(out, toInvitation(row))
	}
	return out, nil
}

func (r *invitationRepository) Get(ctx context.Context, id, workspaceID int64) (*domain.Invitation, error) {
	return oneInvitation(r.q.GetInvitation(ctx, sqlc.GetInvitationParams{ID: id, WorkspaceID: workspaceID}))
}

func (r *invitationRepository) GetPendingByEmail(ctx context.Context, workspaceID int64, email string) (*domain.Invitation, error) {
	return oneInvitation(r.q.GetPendingInvitationByEmail(ctx, sqlc.GetPendingInvitationByEmailParams{WorkspaceID: workspaceID, Email: email}))
}

func (r *invitationRepository) GetByTokenHash(ctx context.Context, tokenHash string) (*domain.Invitation, error) {
	row, err := r.q.GetInvitationByTokenHash(ctx, tokenHash)
	if err != nil {
		return nil, mapErr(err)
	}
	i := toInvitation(sqlc.WorkspaceInvitation{
		ID: row.ID, WorkspaceID: row.WorkspaceID, Email: row.Email, Role: row.Role, Status: row.Status, InvitedBy: row.InvitedBy,
		ExpiresAt: row.ExpiresAt, LastSentAt: row.LastSentAt, LastSendError: row.LastSendError, CreatedAt: row.CreatedAt,
	})
	i.WorkspaceName = row.WorkspaceName
	return &i, nil
}

func (r *invitationRepository) Refresh(ctx context.Context, id int64, tokenHash, role, invitedBy string, expiresAt time.Time) (*domain.Invitation, error) {
	var out *domain.Invitation
	err := r.inTx(ctx, func(q *sqlc.Queries) error {
		row, err := q.RefreshInvitation(ctx, sqlc.RefreshInvitationParams{
			ID: id, TokenHash: tokenHash, Role: role, InvitedBy: invitedBy, ExpiresAt: expiresAt,
		})
		if err != nil {
			return err
		}
		i := toInvitation(row)
		out = &i
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionInvitationResend, TargetType: "invitation", TargetID: idStr(id), TargetName: row.Email, WorkspaceID: row.WorkspaceID,
			Summary: "重新发送对 " + row.Email + " 的邀请", Detail: map[string]any{"role": role, "expiresAt": expiresAt},
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *invitationRepository) MarkSent(ctx context.Context, id int64, sendErr string) error {
	return mapErr(r.q.MarkInvitationSent(ctx, sqlc.MarkInvitationSentParams{ID: id, SendError: sendErr}))
}

func (r *invitationRepository) Revoke(ctx context.Context, id, workspaceID int64) error {
	return r.inTx(ctx, func(q *sqlc.Queries) error {
		email := ""
		if inv, err := q.GetInvitation(ctx, sqlc.GetInvitationParams{ID: id, WorkspaceID: workspaceID}); err == nil {
			email = inv.Email
		}
		if err := affected(q.RevokeInvitation(ctx, sqlc.RevokeInvitationParams{ID: id, WorkspaceID: workspaceID})); err != nil {
			return err
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionInvitationRevoke, TargetType: "invitation", TargetID: idStr(id), TargetName: email, WorkspaceID: workspaceID,
			Summary: "撤销对 " + email + " 的邀请",
		})
	})
}

// accept 在事务内加入空间并核销邀请；核销 0 行说明已被并发使用，整体回滚。
func (r *invitationRepository) accept(ctx context.Context, q *sqlc.Queries, inv *domain.Invitation, userID int64) error {
	if err := q.AddWorkspaceMemberWithRole(ctx, sqlc.AddWorkspaceMemberWithRoleParams{
		WorkspaceID: inv.WorkspaceID, UserID: userID, Role: inv.Role,
	}); err != nil {
		return err
	}
	if err := affected(q.AcceptInvitation(ctx, sqlc.AcceptInvitationParams{
		ID: inv.ID, AcceptedUserID: pgtype.Int8{Int64: userID, Valid: true},
	})); err != nil {
		return err
	}
	return recordAudit(ctx, q, audit.Entry{
		Action: audit.ActionInvitationAccept, TargetType: "invitation", TargetID: idStr(inv.ID), TargetName: inv.Email, WorkspaceID: inv.WorkspaceID,
		Summary: inv.Email + " 接受邀请加入工作空间", Detail: map[string]any{"role": inv.Role, "userId": userID},
	})
}

func (r *invitationRepository) AcceptExisting(ctx context.Context, inv *domain.Invitation, userID int64, emailToBind string) error {
	return r.inTx(ctx, func(q *sqlc.Queries) error {
		if emailToBind != "" {
			if err := affected(q.SetAdminUserEmailIfEmpty(ctx, sqlc.SetAdminUserEmailIfEmptyParams{ID: userID, Email: emailToBind})); err != nil {
				return err
			}
		}
		return r.accept(ctx, q, inv, userID)
	})
}

func (r *invitationRepository) AcceptWithNewUser(ctx context.Context, inv *domain.Invitation, username, displayName, passwordHash string) (*domain.AdminUser, error) {
	var user *domain.AdminUser
	err := r.inTx(ctx, func(q *sqlc.Queries) error {
		row, err := q.CreateAdminUserWithEmail(ctx, sqlc.CreateAdminUserWithEmailParams{
			Username: username, DisplayName: displayName, PasswordHash: passwordHash,
			CreatedBy: "invitation:" + inv.InvitedBy, Email: pgtype.Text{String: inv.Email, Valid: true},
		})
		if err != nil {
			return err
		}
		u := toAdminUser(row)
		user = &u
		// 受邀注册时操作人尚未登录，以新账号自身作为操作人
		actx := reqctx.WithOperatorID(reqctx.WithOperator(ctx, username), u.ID)
		if err := recordAudit(actx, q, audit.Entry{
			Action: audit.ActionRegister, TargetType: "user", TargetID: idStr(u.ID), TargetName: username,
			Summary: "通过邀请注册账号 " + username, Detail: map[string]any{"email": inv.Email},
		}); err != nil {
			return err
		}
		return r.accept(actx, q, inv, u.ID)
	})
	if err != nil {
		return nil, err
	}
	return user, nil
}

func (r *invitationRepository) ListMembers(ctx context.Context, workspaceID int64) ([]domain.WorkspaceMember, error) {
	rows, err := r.q.ListWorkspaceMembers(ctx, workspaceID)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.WorkspaceMember, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.WorkspaceMember{
			UserID: row.UserID, Username: row.Username, DisplayName: row.DisplayName, Email: row.Email.String,
			Status: row.Status, Role: row.Role, LastLoginAt: tsPtr(row.LastLoginAt), JoinedAt: row.JoinedAt,
		})
	}
	return out, nil
}

func (r *invitationRepository) MemberRole(ctx context.Context, workspaceID, userID int64) (string, error) {
	role, err := r.q.GetWorkspaceMemberRole(ctx, sqlc.GetWorkspaceMemberRoleParams{WorkspaceID: workspaceID, UserID: userID})
	return role, mapErr(err)
}

func (r *invitationRepository) RolesByUser(ctx context.Context, userID int64) (map[int64]string, error) {
	rows, err := r.q.ListMemberRolesByUser(ctx, userID)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make(map[int64]string, len(rows))
	for _, row := range rows {
		out[row.WorkspaceID] = row.Role
	}
	return out, nil
}

func (r *invitationRepository) SetMemberRole(ctx context.Context, workspaceID, userID int64, role string) error {
	return r.inTx(ctx, func(q *sqlc.Queries) error {
		if err := affected(q.SetWorkspaceMemberRole(ctx, sqlc.SetWorkspaceMemberRoleParams{WorkspaceID: workspaceID, UserID: userID, Role: role})); err != nil {
			return err
		}
		name := usernameOf(ctx, q, userID)
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionMemberSetRole, TargetType: "user", TargetID: idStr(userID), TargetName: name, WorkspaceID: workspaceID,
			Summary: "将成员 " + name + " 的角色设为 " + role, Detail: map[string]any{"role": role},
		})
	})
}

func (r *invitationRepository) RemoveMember(ctx context.Context, workspaceID, userID int64) error {
	return r.inTx(ctx, func(q *sqlc.Queries) error {
		name := usernameOf(ctx, q, userID)
		if err := affected(q.RemoveWorkspaceMember(ctx, sqlc.RemoveWorkspaceMemberParams{WorkspaceID: workspaceID, UserID: userID})); err != nil {
			return err
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionMemberRemove, TargetType: "user", TargetID: idStr(userID), TargetName: name, WorkspaceID: workspaceID,
			Summary: "移除成员 " + name,
		})
	})
}

func (r *invitationRepository) inTx(ctx context.Context, fn func(q *sqlc.Queries) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(sqlc.New(tx)); err != nil {
		return mapErr(err)
	}
	return tx.Commit(ctx)
}
