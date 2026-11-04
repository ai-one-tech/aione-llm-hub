package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/usecase/port"
)

type adminUserRepository struct{ q *sqlc.Queries }

// NewAdminUserRepository 创建管理端用户仓储。
func NewAdminUserRepository(pool *pgxpool.Pool) port.AdminUserRepository {
	return &adminUserRepository{q: sqlc.New(pool)}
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
	row, err := r.q.CreateAdminUserWithEmail(ctx, sqlc.CreateAdminUserWithEmailParams{
		Username: username, DisplayName: displayName, PasswordHash: passwordHash, CreatedBy: createdBy,
		Email: pgtype.Text{String: email, Valid: true},
	})
	return r.one(row, err)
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
	row, err := r.q.CreateAdminUser(ctx, sqlc.CreateAdminUserParams{
		Username: username, DisplayName: displayName, PasswordHash: passwordHash, CreatedBy: createdBy, IsSuper: isSuper,
	})
	return r.one(row, err)
}

func (r *adminUserRepository) Update(ctx context.Context, id int64, displayName string) (*domain.AdminUser, error) {
	row, err := r.q.UpdateAdminUser(ctx, sqlc.UpdateAdminUserParams{ID: id, DisplayName: displayName})
	return r.one(row, err)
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
	return affected(r.q.SetAdminUserPassword(ctx, sqlc.SetAdminUserPasswordParams{ID: id, PasswordHash: passwordHash}))
}

func (r *adminUserRepository) SetStatus(ctx context.Context, id int64, status string) error {
	return affected(r.q.SetAdminUserStatus(ctx, sqlc.SetAdminUserStatusParams{ID: id, Status: status}))
}

func (r *adminUserRepository) Delete(ctx context.Context, id int64) error {
	return affected(r.q.DeleteAdminUser(ctx, id))
}

func (r *adminUserRepository) TouchLogin(ctx context.Context, id int64) error {
	return mapErr(r.q.TouchAdminUserLogin(ctx, id))
}
