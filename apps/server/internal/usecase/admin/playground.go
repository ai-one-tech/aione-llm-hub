package admin

import (
	"context"
	"strings"
	"unicode/utf8"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

const (
	maxPlaygroundTitle   = 100
	maxPlaygroundContent = 512 * 1024 // 单条消息内容上限（字节）
	maxPlaygroundBatch   = 10
	maxPlaygroundRaw     = 256 * 1024 // 原始响应超过则截断（流式响应可能很大）
)

// PlaygroundUsecase 场景测试会话用例。会话按操作人私有：所有读写都以当前操作人为条件，
// 他人的会话与不存在无法区分（404）。
type PlaygroundUsecase struct{ repo port.PlaygroundRepository }

func NewPlaygroundUsecase(repo port.PlaygroundRepository) *PlaygroundUsecase {
	return &PlaygroundUsecase{repo: repo}
}

// SessionInput 新建/同步会话的可变字段。
type SessionInput struct {
	Title     string
	ApiKeyID  int64
	SceneCode string
	InputMode string
	Options   map[string]any
}

func (in *SessionInput) normalize(requireTitle bool) error {
	in.Title = strings.TrimSpace(in.Title)
	if requireTitle && in.Title == "" {
		return apperr.BadRequest("title 不能为空")
	}
	if utf8.RuneCountInString(in.Title) > maxPlaygroundTitle {
		in.Title = string([]rune(in.Title)[:maxPlaygroundTitle])
	}
	switch in.InputMode {
	case "":
		in.InputMode = domain.PlaygroundModeForm
	case domain.PlaygroundModeForm, domain.PlaygroundModeJSON, domain.PlaygroundModeText:
	default:
		return apperr.BadRequest("inputMode 仅支持 form / json / text")
	}
	if in.Options == nil {
		in.Options = map[string]any{}
	}
	return nil
}

func (in *SessionInput) session(owner string) *domain.PlaygroundSession {
	return &domain.PlaygroundSession{CreatedBy: owner, Title: in.Title, ApiKeyID: in.ApiKeyID, SceneCode: strings.TrimSpace(in.SceneCode), InputMode: in.InputMode, Options: in.Options}
}

func (u *PlaygroundUsecase) List(ctx context.Context, page, pageSize int) ([]domain.PlaygroundSession, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 30
	}
	if pageSize > 100 {
		pageSize = 100
	}
	items, total, err := u.repo.List(ctx, reqctx.Operator(ctx), pageSize, (page-1)*pageSize)
	return items, total, mapRepoErr(err, "", "")
}

func (u *PlaygroundUsecase) Get(ctx context.Context, id int64) (*domain.PlaygroundSession, []domain.PlaygroundMessage, error) {
	s, msgs, err := u.repo.Get(ctx, reqctx.Operator(ctx), id)
	return s, msgs, mapRepoErr(err, "会话不存在", "")
}

func (u *PlaygroundUsecase) Create(ctx context.Context, in SessionInput) (*domain.PlaygroundSession, error) {
	if err := in.normalize(true); err != nil {
		return nil, err
	}
	s, err := u.repo.Create(ctx, in.session(reqctx.Operator(ctx)))
	return s, mapRepoErr(err, "", "")
}

func (u *PlaygroundUsecase) Rename(ctx context.Context, id int64, title string) (*domain.PlaygroundSession, error) {
	in := SessionInput{Title: title}
	if err := in.normalize(true); err != nil {
		return nil, err
	}
	s, err := u.repo.Rename(ctx, reqctx.Operator(ctx), id, in.Title)
	return s, mapRepoErr(err, "会话不存在", "")
}

func (u *PlaygroundUsecase) Delete(ctx context.Context, id int64) error {
	return mapRepoErr(u.repo.Delete(ctx, reqctx.Operator(ctx), id), "会话不存在", "")
}

// Append 追加消息，并把会话当前使用的 Key/场景/模式/选项同步为最近一次调用的值。
func (u *PlaygroundUsecase) Append(ctx context.Context, id int64, in SessionInput, msgs []domain.PlaygroundMessage) (*domain.PlaygroundSession, []domain.PlaygroundMessage, error) {
	if err := in.normalize(false); err != nil {
		return nil, nil, err
	}
	if len(msgs) == 0 {
		return nil, nil, apperr.BadRequest("messages 不能为空")
	}
	if len(msgs) > maxPlaygroundBatch {
		return nil, nil, apperr.BadRequest("单次最多追加 10 条消息")
	}
	for i := range msgs {
		m := &msgs[i]
		switch m.Role {
		case "user", "assistant":
		default:
			return nil, nil, apperr.BadRequest("role 仅支持 user / assistant")
		}
		switch m.Status {
		case "":
			m.Status = domain.CallSuccess
		case domain.CallSuccess, domain.CallFailed, domain.CallInterrupted:
		default:
			return nil, nil, apperr.BadRequest("status 仅支持 success / failed / interrupted")
		}
		if len(m.Content) > maxPlaygroundContent {
			return nil, nil, apperr.BadRequest("消息内容过大")
		}
		m.RawResponse = capRaw(m.RawResponse)
	}
	s, saved, err := u.repo.Append(ctx, reqctx.Operator(ctx), id, in.session(reqctx.Operator(ctx)), msgs)
	return s, saved, mapRepoErr(err, "会话不存在", "")
}

// capRaw 原始响应超限时截断并标注，保持为合法 UTF-8。
func capRaw(s string) string {
	if len(s) <= maxPlaygroundRaw {
		return s
	}
	s = s[:maxPlaygroundRaw]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s + "\n…（已截断）"
}
