package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/usecase/port"
)

type membershipRepository struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
}

// NewMembershipRepository 创建用户-工作空间关系仓储。
func NewMembershipRepository(pool *pgxpool.Pool) port.MembershipRepository {
	return &membershipRepository{pool: pool, q: sqlc.New(pool)}
}

func (r *membershipRepository) List(ctx context.Context) ([]domain.Membership, error) {
	rows, err := r.q.ListMemberships(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Membership, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.Membership{
			Workspace: domain.Workspace{ID: row.WorkspaceID, Code: row.WorkspaceCode, Name: row.WorkspaceName},
			User:      domain.AdminUser{ID: row.UserID, Username: row.Username, DisplayName: row.DisplayName},
		})
	}
	return out, nil
}

func (r *membershipRepository) ListWorkspacesByUser(ctx context.Context, userID int64) ([]domain.Workspace, error) {
	rows, err := r.q.ListWorkspacesByUser(ctx, userID)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Workspace, 0, len(rows))
	for _, row := range rows {
		out = append(out, toWorkspace(row))
	}
	return out, nil
}

func (r *membershipRepository) IsMember(ctx context.Context, workspaceID, userID int64) (bool, error) {
	ok, err := r.q.IsWorkspaceMember(ctx, sqlc.IsWorkspaceMemberParams{WorkspaceID: workspaceID, UserID: userID})
	return ok, mapErr(err)
}

func (r *membershipRepository) SetWorkspaceMembers(ctx context.Context, workspaceID int64, userIDs []int64) error {
	return r.inTx(ctx, func(q *sqlc.Queries) error {
		// 只删除不在新名单内的成员，留任成员保留其角色
		if err := q.DeleteMembersByWorkspaceNotIn(ctx, sqlc.DeleteMembersByWorkspaceNotInParams{WorkspaceID: workspaceID, UserIds: userIDs}); err != nil {
			return err
		}
		return q.AddWorkspaceMembers(ctx, sqlc.AddWorkspaceMembersParams{WorkspaceID: workspaceID, UserIds: userIDs})
	})
}

func (r *membershipRepository) SetUserWorkspaces(ctx context.Context, userID int64, workspaceIDs []int64) error {
	return r.inTx(ctx, func(q *sqlc.Queries) error {
		if err := q.DeleteMembersByUserNotIn(ctx, sqlc.DeleteMembersByUserNotInParams{UserID: userID, WorkspaceIds: workspaceIDs}); err != nil {
			return err
		}
		return q.AddUserWorkspaces(ctx, sqlc.AddUserWorkspacesParams{UserID: userID, WorkspaceIds: workspaceIDs})
	})
}

func (r *membershipRepository) inTx(ctx context.Context, fn func(q *sqlc.Queries) error) error {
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
