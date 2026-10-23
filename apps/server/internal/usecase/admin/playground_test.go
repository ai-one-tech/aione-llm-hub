package admin

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

// memPlayground 内存实现：与真实仓储一样，所有读写都按 owner 过滤。
type memPlayground struct {
	next int64
	sess map[int64]*domain.PlaygroundSession
	msgs map[int64][]domain.PlaygroundMessage
}

func newMemPlayground() *memPlayground {
	return &memPlayground{sess: map[int64]*domain.PlaygroundSession{}, msgs: map[int64][]domain.PlaygroundMessage{}}
}

var _ port.PlaygroundRepository = (*memPlayground)(nil)

func (m *memPlayground) own(owner string, id int64) (*domain.PlaygroundSession, error) {
	s := m.sess[id]
	if s == nil || s.CreatedBy != owner {
		return nil, domain.ErrNotFound
	}
	return s, nil
}
func (m *memPlayground) List(_ context.Context, owner string, _, _ int) ([]domain.PlaygroundSession, int64, error) {
	var out []domain.PlaygroundSession
	for _, s := range m.sess {
		if s.CreatedBy == owner {
			out = append(out, *s)
		}
	}
	return out, int64(len(out)), nil
}
func (m *memPlayground) Get(_ context.Context, owner string, id int64) (*domain.PlaygroundSession, []domain.PlaygroundMessage, error) {
	s, err := m.own(owner, id)
	if err != nil {
		return nil, nil, err
	}
	return s, m.msgs[id], nil
}
func (m *memPlayground) Create(_ context.Context, s *domain.PlaygroundSession) (*domain.PlaygroundSession, error) {
	m.next++
	c := *s
	c.ID = m.next
	m.sess[c.ID] = &c
	return &c, nil
}
func (m *memPlayground) Rename(_ context.Context, owner string, id int64, title string) (*domain.PlaygroundSession, error) {
	s, err := m.own(owner, id)
	if err != nil {
		return nil, err
	}
	s.Title = title
	return s, nil
}
func (m *memPlayground) Append(_ context.Context, owner string, id int64, in *domain.PlaygroundSession, msgs []domain.PlaygroundMessage) (*domain.PlaygroundSession, []domain.PlaygroundMessage, error) {
	s, err := m.own(owner, id)
	if err != nil {
		return nil, nil, err
	}
	s.ApiKeyID, s.SceneCode, s.InputMode, s.Options = in.ApiKeyID, in.SceneCode, in.InputMode, in.Options
	m.msgs[id] = append(m.msgs[id], msgs...)
	return s, msgs, nil
}
func (m *memPlayground) Delete(_ context.Context, owner string, id int64) error {
	if _, err := m.own(owner, id); err != nil {
		return err
	}
	delete(m.sess, id)
	return nil
}

func asUser(name string) context.Context {
	return reqctx.WithOperator(reqctx.WithWorkspace(context.Background(), 1), name)
}

func TestPlaygroundPrivateToOwner(t *testing.T) {
	u := NewPlaygroundUsecase(newMemPlayground())
	a, b := asUser("alice"), asUser("bob")
	s, err := u.Create(a, SessionInput{Title: "t1", SceneCode: "greet"})
	if err != nil {
		t.Fatal(err)
	}

	if items, _, _ := u.List(b, 1, 30); len(items) != 0 {
		t.Fatalf("B 的列表不应包含 A 的会话: %+v", items)
	}
	if items, _, _ := u.List(a, 1, 30); len(items) != 1 {
		t.Fatalf("A 应看到自己的会话: %+v", items)
	}
	if _, _, err := u.Get(b, s.ID); apperr.As(err).Status != 404 {
		t.Fatalf("B 读取 A 的会话应为 404: %v", err)
	}
	if _, err := u.Rename(b, s.ID, "x"); apperr.As(err).Status != 404 {
		t.Fatalf("B 改名应为 404: %v", err)
	}
	msgs := []domain.PlaygroundMessage{{Role: "user", Content: "hi"}}
	if _, _, err := u.Append(b, s.ID, SessionInput{}, msgs); apperr.As(err).Status != 404 {
		t.Fatalf("B 追加应为 404: %v", err)
	}
	if err := u.Delete(b, s.ID); apperr.As(err).Status != 404 {
		t.Fatalf("B 删除应为 404: %v", err)
	}
	if _, msgs, err := u.Get(a, s.ID); err != nil || len(msgs) != 0 {
		t.Fatalf("越权写入不应落库: %v %v", msgs, err)
	}
}

func TestPlaygroundAppendValidatesAndSyncs(t *testing.T) {
	u := NewPlaygroundUsecase(newMemPlayground())
	a := asUser("alice")
	s, _ := u.Create(a, SessionInput{Title: "t"})

	if _, _, err := u.Append(a, s.ID, SessionInput{}, nil); apperr.As(err).Status != 400 {
		t.Fatalf("空消息应 400: %v", err)
	}
	if _, _, err := u.Append(a, s.ID, SessionInput{}, []domain.PlaygroundMessage{{Role: "system"}}); apperr.As(err).Status != 400 {
		t.Fatalf("非法角色应 400: %v", err)
	}
	if _, _, err := u.Append(a, s.ID, SessionInput{InputMode: "xml"}, []domain.PlaygroundMessage{{Role: "user"}}); apperr.As(err).Status != 400 {
		t.Fatalf("非法输入模式应 400: %v", err)
	}
	got, saved, err := u.Append(a, s.ID, SessionInput{ApiKeyID: 7, SceneCode: "greet", InputMode: "json"},
		[]domain.PlaygroundMessage{{Role: "user", Content: "{}"}, {Role: "assistant", Content: "ok", TraceID: "tr_1"}})
	if err != nil || len(saved) != 2 || saved[0].Status != domain.CallSuccess {
		t.Fatalf("追加失败: %v %+v", err, saved)
	}
	if got.ApiKeyID != 7 || got.SceneCode != "greet" || got.InputMode != "json" {
		t.Fatalf("会话应同步最近一次调用的 Key/场景/模式: %+v", got)
	}
}

func TestCapRaw(t *testing.T) {
	if got := capRaw("short"); got != "short" {
		t.Fatalf("未超限应原样返回: %q", got)
	}
	big := strings.Repeat("中", maxPlaygroundRaw) // 多字节字符，截断点可能落在字符中间
	got := capRaw(big)
	if !utf8.ValidString(got) || !strings.HasSuffix(got, "（已截断）") || len(got) > maxPlaygroundRaw+16 {
		t.Fatalf("截断结果不合法: len=%d", len(got))
	}
}
