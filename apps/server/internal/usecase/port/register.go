package port

import (
	"context"
	"time"
)

// EmailCode 一条邮箱验证码记录（仅存哈希）。
type EmailCode struct {
	ID         int64
	Email      string
	CodeHash   string
	Attempts   int
	ExpiresAt  time.Time
	ConsumedAt *time.Time
	CreatedAt  time.Time
}

// EmailCodeRepository 邮箱验证码存储端口。
type EmailCodeRepository interface {
	Create(ctx context.Context, email, codeHash string, expiresAt time.Time) error
	// Latest 返回该邮箱最近一条记录，没有则 domain.ErrNotFound。
	Latest(ctx context.Context, email string) (*EmailCode, error)
	AddAttempt(ctx context.Context, id int64) error
	// Consume 标记已使用；已被使用过返回 domain.ErrNotFound（防并发重复消费）。
	Consume(ctx context.Context, id int64) error
	DeleteStale(ctx context.Context) error
}

// Mailer 邮件发送端口。
type Mailer interface {
	Send(ctx context.Context, to, subject, html, text string) error
}
