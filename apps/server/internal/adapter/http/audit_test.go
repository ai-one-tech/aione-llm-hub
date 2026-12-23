package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/pkg/session"
	"aione-llm-hub/server/internal/usecase/admin"
)

type fakeAuditRepo struct {
	gotPage, gotSize int
	gotFilter        domain.AuditFilter
}

func (f *fakeAuditRepo) Record(context.Context, audit.Entry) error { return nil }
func (f *fakeAuditRepo) List(_ context.Context, flt domain.AuditFilter, page, size int) ([]domain.AuditLog, int64, error) {
	f.gotFilter, f.gotPage, f.gotSize = flt, page, size
	return []domain.AuditLog{{ID: 1, Operator: "root", Action: "user.create", Summary: "创建用户 x", Success: true, Detail: []byte(`{"a":1}`)}}, 1, nil
}
func (f *fakeAuditRepo) Get(_ context.Context, id int64) (*domain.AuditLog, error) {
	if id != 1 {
		return nil, domain.ErrNotFound
	}
	return &domain.AuditLog{ID: 1, Operator: "root", Action: "user.create", Summary: "s", Detail: []byte(`{"a":1}`)}, nil
}
func (f *fakeAuditRepo) Purge(context.Context, time.Time) (int64, error) { return 0, nil }

type auditEnv struct {
	h      http.Handler
	repo   *fakeAuditRepo
	signer *session.Signer
}

func newAuditHTTP(t *testing.T) *auditEnv {
	t.Helper()
	users := &mhUsers{byID: map[int64]*domain.AdminUser{
		1: {ID: 1, Username: "boss", Status: domain.StatusActive},
		4: {ID: 4, Username: "root", IsSuper: true, Status: domain.StatusActive},
	}}
	repo := &fakeAuditRepo{}
	h := NewRouter(Deps{
		Env: "local-dev", Auth: admin.NewAuthUsecase(users), Audit: admin.NewAuditUsecase(repo),
		SessionSecret: "s3cret-s3cret-s3cret-s3cret", SessionTTL: func() time.Duration { return time.Hour },
	})
	return &auditEnv{h: h, repo: repo, signer: session.NewSigner("s3cret-s3cret-s3cret-s3cret")}
}

func (e *auditEnv) get(path, user string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: e.signer.Issue(user, time.Hour)})
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, req)
	return w
}

func TestAuditList_ForbiddenForNonSuper(t *testing.T) {
	e := newAuditHTTP(t)
	for _, p := range []string{"/api/admin/audit-logs", "/api/admin/audit-logs/1"} {
		if w := e.get(p, "boss"); w.Code != 403 {
			t.Fatalf("%s 非超管应 403, got %d", p, w.Code)
		}
		if w := e.get(p, "root"); w.Code != 200 {
			t.Fatalf("%s 超管应 200, got %d %s", p, w.Code, w.Body)
		}
	}
}

func TestAuditList_PageSizeCappedAndFilters(t *testing.T) {
	e := newAuditHTTP(t)
	w := e.get("/api/admin/audit-logs?pageSize=9999&operator=root&action=user&success=false&keyword=abc", "root")
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if e.repo.gotSize != 200 || e.repo.gotPage != 1 {
		t.Fatalf("pageSize 应封顶 200、page 默认 1: page=%d size=%d", e.repo.gotPage, e.repo.gotSize)
	}
	f := e.repo.gotFilter
	if f.Operator != "root" || f.Action != "user" || f.Keyword != "abc" || f.Success == nil || *f.Success {
		t.Fatalf("过滤参数未透传: %+v", f)
	}
	if !strings.Contains(w.Body.String(), `"targetName"`) || !strings.Contains(w.Body.String(), `"createdAt"`) {
		t.Fatalf("响应字段应为 camelCase: %s", w.Body)
	}
}

func TestAuditList_InvertedRangeBadRequest(t *testing.T) {
	e := newAuditHTTP(t)
	w := e.get("/api/admin/audit-logs?from=2026-12-10T00:00:00Z&to=2026-12-01T00:00:00Z", "root")
	if w.Code != 400 {
		t.Fatalf("from > to 应 400, got %d %s", w.Code, w.Body)
	}
}

func TestAuditGet_NotFound(t *testing.T) {
	e := newAuditHTTP(t)
	if w := e.get("/api/admin/audit-logs/999", "root"); w.Code != 404 {
		t.Fatalf("不存在应 404, got %d", w.Code)
	}
}
