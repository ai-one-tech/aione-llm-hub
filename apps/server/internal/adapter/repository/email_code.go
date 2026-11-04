package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/usecase/port"
)

type emailCodeRepository struct{ q *sqlc.Queries }

// NewEmailCodeRepository 创建邮箱验证码仓储。
func NewEmailCodeRepository(pool *pgxpool.Pool) port.EmailCodeRepository {
	return &emailCodeRepository{q: sqlc.New(pool)}
}

func (r *emailCodeRepository) Create(ctx context.Context, email, codeHash string, expiresAt time.Time) error {
	return mapErr(r.q.CreateEmailCode(ctx, sqlc.CreateEmailCodeParams{Email: email, CodeHash: codeHash, ExpiresAt: expiresAt}))
}

func (r *emailCodeRepository) Latest(ctx context.Context, email string) (*port.EmailCode, error) {
	row, err := r.q.GetLatestEmailCode(ctx, email)
	if err != nil {
		return nil, mapErr(err)
	}
	return &port.EmailCode{
		ID: row.ID, Email: row.Email, CodeHash: row.CodeHash, Attempts: int(row.Attempts),
		ExpiresAt: row.ExpiresAt, ConsumedAt: tsPtr(row.ConsumedAt), CreatedAt: row.CreatedAt,
	}, nil
}

func (r *emailCodeRepository) AddAttempt(ctx context.Context, id int64) error {
	return mapErr(r.q.AddEmailCodeAttempt(ctx, id))
}

func (r *emailCodeRepository) Consume(ctx context.Context, id int64) error {
	return affected(r.q.ConsumeEmailCode(ctx, id))
}

func (r *emailCodeRepository) DeleteStale(ctx context.Context) error {
	return mapErr(r.q.DeleteExpiredEmailCodes(ctx))
}
