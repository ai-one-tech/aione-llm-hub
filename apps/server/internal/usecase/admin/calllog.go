package admin

import (
	"context"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

const (
	maxLogSpan       = 30 * 24 * time.Hour
	maxPageSize      = 500
)

// CallLogUsecase 调用日志查询用例（工作空间取自 ctx）。
type CallLogUsecase struct {
	repo port.CallLogRepository
	now  func() time.Time
}

func NewCallLogUsecase(repo port.CallLogRepository) *CallLogUsecase {
	return &CallLogUsecase{repo: repo, now: time.Now}
}

// Search 未传时间范围则查全部；显式指定开始时间时最大跨度 30 天。
func (u *CallLogUsecase) Search(ctx context.Context, f port.CallLogFilter) ([]domain.CallLogItem, int64, error) {
	ws, ok := reqctx.WorkspaceID(ctx)
	if !ok {
		return nil, 0, apperr.BadRequest("缺少工作空间")
	}
	f.WorkspaceID = ws
	now := u.now()
	if f.To.IsZero() {
		f.To = now.Add(time.Minute)
	}
	// 未传开始时间：不限下界（日志按保留期自动清理）；仅在显式给出开始时间时校验跨度
	if f.From.IsZero() {
		f.From = time.Unix(0, 0)
	} else {
		if !f.To.After(f.From) {
			return nil, 0, apperr.BadRequest("结束时间必须晚于开始时间")
		}
		if f.To.Sub(f.From) > maxLogSpan {
			return nil, 0, apperr.BadRequest("时间跨度最大 30 天")
		}
	}
	switch f.Status {
	case "", domain.CallSuccess, domain.CallFailed, domain.CallInterrupted:
	default:
		return nil, 0, apperr.BadRequest("status 仅支持 success / failed / interrupted")
	}
	switch f.EntryType {
	case "", domain.EntryInvoke, domain.EntryOpenAI:
	default:
		return nil, 0, apperr.BadRequest("entryType 仅支持 invoke / openai")
	}
	switch f.Source {
	case "", domain.SourceAPI, domain.SourcePlayground:
	default:
		return nil, 0, apperr.BadRequest("source 仅支持 api / playground")
	}
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 20
	}
	if f.PageSize > maxPageSize {
		f.PageSize = maxPageSize
	}
	items, total, err := u.repo.Search(ctx, f)
	if err != nil {
		return nil, 0, apperr.Internal(err)
	}
	return items, total, nil
}

func (u *CallLogUsecase) Get(ctx context.Context, id int64) (*domain.CallLogDetail, error) {
	ws, ok := reqctx.WorkspaceID(ctx)
	if !ok {
		return nil, apperr.BadRequest("缺少工作空间")
	}
	d, err := u.repo.Get(ctx, ws, id)
	return d, mapRepoErr(err, "日志不存在", "")
}
