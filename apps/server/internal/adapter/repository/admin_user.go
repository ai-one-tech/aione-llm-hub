package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

type adminUserRepository struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
}

// NewAdminUserRepository 创建管理端用户仓储。
func NewAdminUserRepository(pool *pgxpool.Pool) port.AdminUserRepository {
	return &adminUserRepository{pool: pool, q: sqlc.New(pool)}
}

func toAdminUser(r sqlc.AdminUser) domain.AdminUser {
	return domain.AdminUser{
		ID: r.ID, Username: r.Username, DisplayName: r.DisplayName, Email: r.Email.String, PasswordHash: r.PasswordHash,
		IsSuper: r.IsSuper, Status: r.Status, LastLoginAt: tsPtr(r.LastLoginAt), CreatedBy: r.CreatedBy,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func (r *adminUserRepository) one(row sqlc.AdminUser, err error) (*domain.AdminUser, error) {
	if err != nil {
		return nil, mapErr(err)
	}
	u := toAdminUser(row)
	return &u, nil
}

func (r *adminUserRepository) List(ctx context.Context) ([]domain.AdminUser, error) {
	rows, err := r.q.ListAdminUsers(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.AdminUser, 0, len(rows))
	for _, row := range rows {
		out = append(out, toAdminUser(row))
	}
	return out, nil
}

func (r *adminUserRepository) Get(ctx context.Context, id int64) (*domain.AdminUser, error) {
	row, err := r.q.GetAdminUser(ctx, id)
	return r.one(row, err)
}

func (r *adminUserRepository) GetByUsername(ctx context.Context, username string) (*domain.AdminUser, error) {
	row, err := r.q.GetAdminUserByUsername(ctx, username)
	return r.one(row, err)
}

func (r *adminUserRepository) GetByEmail(ctx context.Context, email string) (*domain.AdminUser, error) {
	row, err := r.q.GetAdminUserByEmail(ctx, pgtype.Text{String: email, Valid: true})
	return r.one(row, err)
}

func (r *adminUserRepository) CreateWithEmail(ctx context.Context, username, displayName, email, passwordHash, createdBy string) (*domain.AdminUser, error) {
	var out *domain.AdminUser
	err := withTx(ctx, r.pool, func(q *sqlc.Queries) error {
		row, err := q.CreateAdminUserWithEmail(ctx, sqlc.CreateAdminUserWithEmailParams{
			Username: username, DisplayName: displayName, PasswordHash: passwordHash, CreatedBy: createdBy,
			Email: pgtype.Text{String: email, Valid: true},
		})
		if err != nil {
			return err
		}
		u := toAdminUser(row)
		out = &u
		// 注册场景下操作人尚未登录，以新账号自身作为操作人
		actx := reqctx.WithOperatorID(reqctx.WithOperator(ctx, username), u.ID)
		return recordAudit(actx, q, audit.Entry{
			Action: audit.ActionRegister, TargetType: "user", TargetID: idStr(u.ID), TargetName: username,
			Summary: "注册账号 " + username, Detail: map[string]any{"email": email},
		})
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}

func (r *adminUserRepository) Count(ctx context.Context) (int64, error) {
	n, err := r.q.CountAdminUsers(ctx)
	return n, mapErr(err)
}

func (r *adminUserRepository) CountActive(ctx context.Context) (int64, error) {
	n, err := r.q.CountActiveAdminUsers(ctx)
	return n, mapErr(err)
}

func (r *adminUserRepository) Create(ctx context.Context, username, displayName, passwordHash, createdBy string, isSuper bool) (*domain.AdminUser, error) {
	var out *domain.AdminUser
	err := withTx(ctx, r.pool, func(q *sqlc.Queries) error {
		row, err := q.CreateAdminUser(ctx, sqlc.CreateAdminUserParams{
			Username: username, DisplayName: displayName, PasswordHash: passwordHash, CreatedBy: createdBy, IsSuper: isSuper,
		})
		if err != nil {
			return err
		}
		u := toAdminUser(row)
		out = &u
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionUserCreate, TargetType: "user", TargetID: idStr(u.ID), TargetName: username,
			Summary: "创建用户 " + username, Detail: map[string]any{"displayName": displayName, "isSuper": isSuper},
		})
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}

func (r *adminUserRepository) Update(ctx context.Context, id int64, displayName string) (*domain.AdminUser, error) {
	var out *domain.AdminUser
	err := withTx(ctx, r.pool, func(q *sqlc.Queries) error {
		row, err := q.UpdateAdminUser(ctx, sqlc.UpdateAdminUserParams{ID: id, DisplayName: displayName})
		if err != nil {
			return err
		}
		u := toAdminUser(row)
		out = &u
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionUserUpdate, TargetType: "user", TargetID: idStr(id), TargetName: u.Username,
			Summary: "更新用户 " + u.Username, Detail: map[string]any{"changedFields": []string{"displayName"}, "displayName": displayName},
		})
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}

// usernameOf 在事务内取用户名用于审计展示；取不到时返回空串。
func usernameOf(ctx context.Context, q *sqlc.Queries, id int64) string {
	if u, err := q.GetAdminUser(ctx, id); err == nil {
		return u.Username
	}
	return ""
}

func affected(n int64, err error) error {
	if err != nil {
		return mapErr(err)
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *adminUserRepository) SetPassword(ctx context.Context, id int64, passwordHash string) error {
	return withTx(ctx, r.pool, func(q *sqlc.Queries) error {
		if err := affected(q.SetAdminUserPassword(ctx, sqlc.SetAdminUserPasswordParams{ID: id, PasswordHash: passwordHash})); err != nil {
			return err
		}
		name := usernameOf(ctx, q, id)
		e := audit.Entry{Action: audit.ActionUserResetPassword, TargetType: "user", TargetID: idStr(id), TargetName: name, Summary: "重置用户 " + name + " 的密码"}
		if reqctx.OperatorID(ctx) == id { // 本人操作即修改自己的密码
			e.Action, e.Summary = audit.ActionChangePassword, "修改自己的密码"
		}
		return recordAudit(ctx, q, e)
	})
}

func (r *adminUserRepository) SetStatus(ctx context.Context, id int64, status string) error {
	return withTx(ctx, r.pool, func(q *sqlc.Queries) error {
		if err := affected(q.SetAdminUserStatus(ctx, sqlc.SetAdminUserStatusParams{ID: id, Status: status})); err != nil {
			return err
		}
		name := usernameOf(ctx, q, id)
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionUserSetStatus, TargetType: "user", TargetID: idStr(id), TargetName: name,
			Summary: statusLabel(status) + "用户 " + name, Detail: map[string]any{"status": status},
		})
	})
}

func (r *adminUserRepository) Delete(ctx context.Context, id int64) error {
	return withTx(ctx, r.pool, func(q *sqlc.Queries) error {
		name := usernameOf(ctx, q, id)
		if err := affected(q.DeleteAdminUser(ctx, id)); err != nil {
			return err
		}
		return recordAudit(ctx, q, audit.Entry{
			Action: audit.ActionUserDelete, TargetType: "user", TargetID: idStr(id), TargetName: name, Summary: "删除用户 " + name,
		})
	})
}

func (r *adminUserRepository) TouchLogin(ctx context.Context, id int64) error {
	return mapErr(r.q.TouchAdminUserLogin(ctx, id))
}
