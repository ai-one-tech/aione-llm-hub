package admin

import (
	"context"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

const maxUsageDays = 366

// UsageUsecase 用量统计查询用例（工作空间取自 ctx）。
type UsageUsecase struct {
	repo port.UsageRepository
	now  func() time.Time
}

func NewUsageUsecase(repo port.UsageRepository) *UsageUsecase {
	return &UsageUsecase{repo: repo, now: time.Now}
}

func day(t time.Time) time.Time {
	t = t.In(time.Local)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

// normalizeRange 缺省为最近 7 天（含今天）。
func (u *UsageUsecase) normalizeRange(from, to time.Time) (time.Time, time.Time, error) {
	if to.IsZero() {
		to = u.now()
	}
	to = day(to)
	if from.IsZero() {
		from = to.AddDate(0, 0, -6)
	}
	from = day(from)
	if to.Before(from) {
		return from, to, apperr.BadRequest("结束日期不能早于开始日期")
	}
	if int(to.Sub(from).Hours()/24)+1 > maxUsageDays {
		return from, to, apperr.BadRequest("日期跨度最大 366 天")
	}
	return from, to, nil
}

// Trend 返回每日用量，无数据的日期补 0。
func (u *UsageUsecase) Trend(ctx context.Context, from, to time.Time, sceneID *int64) ([]domain.UsagePoint, error) {
	ws, ok := reqctx.WorkspaceID(ctx)
	if !ok {
		return nil, apperr.BadRequest("缺少工作空间")
	}
	from, to, err := u.normalizeRange(from, to)
	if err != nil {
		return nil, err
	}
	rows, err := u.repo.Trend(ctx, ws, from, to, sceneID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	byDate := make(map[string]domain.UsagePoint, len(rows))
	for _, r := range rows {
		byDate[r.Date] = r
	}
	var out []domain.UsagePoint
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		k := d.Format("2006-01-02")
		if p, ok := byDate[k]; ok {
			out = append(out, p)
		} else {
			out = append(out, domain.UsagePoint{Date: k})
		}
	}
	return out, nil
}

// Rank 按维度（scene / version / model / apiKey）分组；sort 为 cost 时按费用降序，缺省按 token 降序。
func (u *UsageUsecase) Rank(ctx context.Context, dim string, from, to time.Time, limit int, sort string) ([]domain.UsageRankItem, error) {
	ws, ok := reqctx.WorkspaceID(ctx)
	if !ok {
		return nil, apperr.BadRequest("缺少工作空间")
	}
	switch dim {
	case "scene", "version", "model", "apiKey", "clientIp":
	default:
		return nil, apperr.BadRequest("by 仅支持 scene / version / model / apiKey / clientIp")
	}
	switch sort {
	case "", "token", "cost":
	default:
		return nil, apperr.BadRequest("sort 仅支持 token / cost")
	}
	from, to, err := u.normalizeRange(from, to)
	if err != nil {
		return nil, err
	}
	if limit < 1 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	rows, err := u.repo.Rank(ctx, ws, dim, from, to, limit, sort)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return rows, nil
}
