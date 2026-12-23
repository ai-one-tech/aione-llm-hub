package admin

import (
	"context"
	"errors"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/usecase/port"
)

const (
	auditDefaultPageSize = 20
	auditMaxPageSize     = 200
)

// AuditUsecase 审计日志查询与保留期限清理。调用方（HTTP 层）须保证仅超级管理员可达。
type AuditUsecase struct {
	repo port.AuditRepository
	now  func() time.Time
}

func NewAuditUsecase(repo port.AuditRepository) *AuditUsecase {
	return &AuditUsecase{repo: repo, now: time.Now}
}

// List 分页查询；pageSize 默认 20、上限 200，时间范围倒置返回 400。
func (u *AuditUsecase) List(ctx context.Context, f domain.AuditFilter, page, pageSize int) ([]domain.AuditLog, int64, error) {
	if f.From != nil && f.To != nil && f.From.After(*f.To) {
		return nil, 0, apperr.BadRequest("开始时间不能晚于结束时间")
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = auditDefaultPageSize
	} else if pageSize > auditMaxPageSize {
		pageSize = auditMaxPageSize
	}
	items, total, err := u.repo.List(ctx, f, page, pageSize)
	if err != nil {
		return nil, 0, apperr.Internal(err)
	}
	return items, total, nil
}

func (u *AuditUsecase) Get(ctx context.Context, id int64) (*domain.AuditLog, error) {
	l, err := u.repo.Get(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, apperr.NotFound("审计记录不存在")
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return l, nil
}

// PurgeExpired 删除超过保留天数的记录；days<=0 表示永久保留，不做任何事。
// 有删除时记一条 audit.purge（source=system）。
func (u *AuditUsecase) PurgeExpired(ctx context.Context, now time.Time, days int) (int64, error) {
	if days <= 0 {
		return 0, nil
	}
	n, err := u.repo.Purge(ctx, now.AddDate(0, 0, -days))
	if err != nil {
		return 0, err
	}
	if n > 0 {
		emitAudit(ctx, u.repo, audit.Entry{
			Action: audit.ActionAuditPurge, TargetType: "audit_log", TargetID: "batch",
			Summary: "清理过期审计日志", Detail: map[string]any{"deleted": n, "retentionDays": days},
		})
	}
	return n, nil
}
