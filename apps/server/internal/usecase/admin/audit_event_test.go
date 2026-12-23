package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

// fakeRecorder 收集审计事件，并记下写入时 context 里的操作人与来源。
type fakeRecorder struct {
	entries []audit.Entry
	ops     []string
	sources []string
	err     error
}

func (f *fakeRecorder) Record(ctx context.Context, e audit.Entry) error {
	f.entries = append(f.entries, e)
	f.ops = append(f.ops, reqctx.Operator(ctx))
	f.sources = append(f.sources, reqctx.Source(ctx))
	return f.err
}

func authWithUser(t *testing.T, rec *fakeRecorder) *AuthUsecase {
	t.Helper()
	users := newFakeUsers()
	hash, _ := bcrypt.GenerateFromPassword([]byte("right-pass"), bcrypt.MinCost)
	if _, err := users.Create(context.Background(), "alice", "A", string(hash), "t", false); err != nil {
		t.Fatal(err)
	}
	return NewAuthUsecase(users).WithAudit(rec)
}

func TestLogin_FailedRecordsAudit(t *testing.T) {
	rec := &fakeRecorder{}
	u := authWithUser(t, rec)
	ctx := context.Background()

	long := strings.Repeat("x", 200)
	_, _ = u.Login(ctx, "nobody", "whatever")  // 账号不存在
	_, _ = u.Login(ctx, "alice", "wrong-pass") // 密码错误
	_, _ = u.Login(ctx, long, "whatever")      // 超长账号名

	if len(rec.entries) != 3 {
		t.Fatalf("want 3 entries, got %d", len(rec.entries))
	}
	for _, e := range rec.entries {
		if e.Action != audit.ActionLoginFailed || !e.Failed {
			t.Fatalf("应为失败的 login_failed: %+v", e)
		}
	}
	if rec.entries[0].Summary != rec.entries[1].Summary {
		t.Fatalf("账号不存在与密码错误的摘要必须一致: %q vs %q", rec.entries[0].Summary, rec.entries[1].Summary)
	}
	if rec.ops[0] != "nobody" || rec.ops[1] != "alice" {
		t.Fatalf("operator 应为尝试的账号名: %v", rec.ops)
	}
	if len(rec.ops[2]) != 64 {
		t.Fatalf("超长账号名应截断到 64: len=%d", len(rec.ops[2]))
	}
}

func TestLogin_SuccessRecordsAudit(t *testing.T) {
	rec := &fakeRecorder{}
	u := authWithUser(t, rec)
	if _, err := u.Login(context.Background(), "alice", "right-pass"); err != nil {
		t.Fatal(err)
	}
	if len(rec.entries) != 1 || rec.entries[0].Action != audit.ActionLoginSuccess || rec.ops[0] != "alice" {
		t.Fatalf("entries=%+v ops=%v", rec.entries, rec.ops)
	}
}

func TestLogin_AuditFailureDoesNotBlockLogin(t *testing.T) {
	rec := &fakeRecorder{err: errors.New("db down")}
	u := authWithUser(t, rec)
	if _, err := u.Login(context.Background(), "alice", "right-pass"); err != nil {
		t.Fatalf("登录审计写入失败不应影响登录: %v", err)
	}
}

type fakeSQLConsole struct{ err error }

func (f fakeSQLConsole) Exec(context.Context, string, int) (*domain.SQLResult, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &domain.SQLResult{Affected: 3}, nil
}

func TestSQLConsole_FailedSQLStillAudited(t *testing.T) {
	rec := &fakeRecorder{}
	u := NewSQLConsoleUsecase(fakeSQLConsole{err: errors.New("syntax error")}).WithAudit(rec)
	ctx := reqctx.WithOperator(context.Background(), "root")
	if _, err := u.Exec(ctx, "DELETE FROM nothing"); err == nil {
		t.Fatal("应返回执行错误")
	}
	if len(rec.entries) != 1 {
		t.Fatalf("失败的 SQL 也必须记录: %d", len(rec.entries))
	}
	e := rec.entries[0]
	if e.Action != audit.ActionSQLConsoleExec || !e.Failed || rec.sources[0] != audit.SourceSQLConsole {
		t.Fatalf("entry=%+v source=%v", e, rec.sources)
	}
	if e.Detail["sql"] != "DELETE FROM nothing" {
		t.Fatalf("detail 应含 SQL 原文: %v", e.Detail)
	}
}

func TestSQLConsole_TruncatesLongSQL(t *testing.T) {
	rec := &fakeRecorder{}
	u := NewSQLConsoleUsecase(fakeSQLConsole{}).WithAudit(rec)
	_, _ = u.Exec(context.Background(), "SELECT '"+strings.Repeat("a", 5000)+"'")
	if got := rec.entries[0].Detail["sql"].(string); len(got) > 2003 {
		t.Fatalf("SQL 应截断到 2000 字符(+省略号): len=%d", len(got))
	}
}

func TestSettingsUpdate_AuditHidesSensitiveValue(t *testing.T) {
	rec := &fakeRecorder{}
	u := NewSettingsUsecase(newFake()).WithAudit(rec)
	_, err := u.Update(context.Background(), map[string]string{
		"LOG_LEVEL": "debug", "SESSION_SECRET": "brand-new-secret-value",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.entries) != 1 || rec.entries[0].Action != audit.ActionSettingUpdate {
		t.Fatalf("entries=%+v", rec.entries)
	}
	dump := rec.entries[0].Summary + " " + toJSON(rec.entries[0].Detail)
	if strings.Contains(dump, "brand-new-secret-value") || strings.Contains(dump, "abcdefghijklmnop") {
		t.Fatalf("审计内容含敏感值: %s", dump)
	}
	if !strings.Contains(dump, "SESSION_SECRET") || !strings.Contains(dump, "LOG_LEVEL") {
		t.Fatalf("应记录被修改的键名: %s", dump)
	}
}

func toJSON(m map[string]any) string {
	b, _ := json.Marshal(m)
	return string(b)
}

// 记录 Create 调用时 context 是否处于逐条审计静默状态。
type mutedScenes struct {
	xferScenes
	mutedSeen []bool
}

func (m *mutedScenes) Create(ctx context.Context, s *domain.Scene) (*domain.Scene, error) {
	m.mutedSeen = append(m.mutedSeen, reqctx.AuditMuted(ctx))
	return m.xferScenes.Create(ctx, s)
}

func TestSceneImport_MutesPerItemAndRecordsOneSummary(t *testing.T) {
	repo := &mutedScenes{}
	rec := &fakeRecorder{}
	u := NewSceneUsecase(repo, noopInv{}).WithAudit(rec)
	u.SetModelResolver(xferProviders{}, xferModels{})
	d := xferData(ModelRef{Type: "openai_compatible", BaseURL: "https://a.com/v1", ModelID: "gpt-x"}, "imp1")
	res, err := u.Import(reqctx.WithOperator(context.Background(), "root"), d)
	if err != nil || len(res.Imported) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if len(repo.mutedSeen) != 1 || !repo.mutedSeen[0] {
		t.Fatalf("导入时逐条审计必须静默: %v", repo.mutedSeen)
	}
	if len(rec.entries) != 1 || rec.entries[0].Action != audit.ActionSceneImport {
		t.Fatalf("应只有一条 scene.import 汇总: %+v", rec.entries)
	}
	if rec.entries[0].Detail["imported"] == nil {
		t.Fatalf("汇总应带已导入编码: %v", rec.entries[0].Detail)
	}
}

type syncProviders struct{ port.ProviderRepository }

func (syncProviders) Get(context.Context, int64) (*domain.Provider, error) {
	return &domain.Provider{ID: 1, Type: "openai_compatible", BaseURL: "https://a", Status: domain.StatusActive}, nil
}

type syncModels struct {
	fakeModels
	muted []bool
}

func (m *syncModels) Create(ctx context.Context, x *domain.Model) (*domain.Model, error) {
	m.muted = append(m.muted, reqctx.AuditMuted(ctx))
	return x, nil
}

type fixedLister struct{}

func (fixedLister) ListModels(context.Context, string, string, string) ([]port.RemoteModel, error) {
	return []port.RemoteModel{{ID: "a", Name: "a"}, {ID: "b", Name: "b"}, {ID: "c", Name: "c"}}, nil
}

func TestSyncRemoteModels_MutesPerModelAndRecordsOneSummary(t *testing.T) {
	rec := &fakeRecorder{}
	sm := &syncModels{}
	u := NewProviderUsecase(syncProviders{}, sm, nil).WithAudit(rec)
	u.SetModelLister(fixedLister{})
	res, err := u.SyncRemoteModels(context.Background(), 1)
	if err != nil || res.Added != 3 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	for _, m := range sm.muted {
		if !m {
			t.Fatalf("同步时逐个模型的审计必须静默: %v", sm.muted)
		}
	}
	if len(rec.entries) != 1 || rec.entries[0].Action != audit.ActionProviderSyncModels || rec.entries[0].Detail["added"] != 3 {
		t.Fatalf("应只有一条 sync 汇总: %+v", rec.entries)
	}
}

type purgeRepo struct {
	fakeRecorder
	purgedBefore time.Time
	n            int64
	calls        int
}

func (p *purgeRepo) List(context.Context, domain.AuditFilter, int, int) ([]domain.AuditLog, int64, error) {
	return nil, 0, nil
}
func (p *purgeRepo) Get(context.Context, int64) (*domain.AuditLog, error) {
	return nil, domain.ErrNotFound
}
func (p *purgeRepo) Purge(_ context.Context, before time.Time) (int64, error) {
	p.calls++
	p.purgedBefore = before
	return p.n, nil
}

func TestPurgeExpired_ZeroDaysKeepsForever(t *testing.T) {
	repo := &purgeRepo{n: 5}
	n, err := NewAuditUsecase(repo).PurgeExpired(context.Background(), time.Now(), 0)
	if err != nil || n != 0 || repo.calls != 0 {
		t.Fatalf("days=0 不应执行清理: n=%d err=%v calls=%d", n, err, repo.calls)
	}
}

func TestPurgeExpired_RecordsPurgeEntry(t *testing.T) {
	repo := &purgeRepo{n: 7}
	now := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	n, err := NewAuditUsecase(repo).PurgeExpired(context.Background(), now, 365)
	if err != nil || n != 7 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if !repo.purgedBefore.Equal(now.AddDate(0, 0, -365)) {
		t.Fatalf("截止时间错误: %v", repo.purgedBefore)
	}
	if len(repo.entries) != 1 || repo.entries[0].Action != audit.ActionAuditPurge || repo.entries[0].Detail["deleted"] != int64(7) {
		t.Fatalf("应记录一条 audit.purge: %+v", repo.entries)
	}
}

func TestPurgeExpired_NothingDeletedNoEntry(t *testing.T) {
	repo := &purgeRepo{n: 0}
	if _, err := NewAuditUsecase(repo).PurgeExpired(context.Background(), time.Now(), 30); err != nil {
		t.Fatal(err)
	}
	if len(repo.entries) != 0 {
		t.Fatalf("没有删除任何行时不应记录: %+v", repo.entries)
	}
}

// ---- 终审修复：I-4 / I-5 / I-6 / I-7 ----

func TestEmitAudit_SurvivesCancelledContext(t *testing.T) {
	rec := &ctxProbeRecorder{}
	ctx, cancel := context.WithCancel(reqctx.WithOperator(context.Background(), "root"))
	cancel() // 例如 SQL 控制台点“停止”或客户端断开
	emitAudit(ctx, rec, audit.Entry{Action: "sql_console.exec", Summary: "x"})
	if !rec.called || rec.ctxErr != nil {
		t.Fatalf("审计写入不应受请求取消影响: called=%v ctxErr=%v", rec.called, rec.ctxErr)
	}
	if rec.operator != "root" {
		t.Fatalf("去掉取消后 ctx 里的操作人必须保留: %q", rec.operator)
	}
}

type ctxProbeRecorder struct {
	called   bool
	ctxErr   error
	operator string
}

func (c *ctxProbeRecorder) Record(ctx context.Context, _ audit.Entry) error {
	c.called, c.ctxErr, c.operator = true, ctx.Err(), reqctx.Operator(ctx)
	return nil
}

func TestEmitAudit_LogsFullEntryWhenWriteFails(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	rec := &fakeRecorder{err: errors.New("db down")}
	emitAudit(context.Background(), rec, audit.Entry{Action: "scene.import", Summary: "导入场景：成功 3 个", Detail: map[string]any{"importedCount": 3}})
	out := buf.String()
	if !strings.Contains(out, "scene.import") || !strings.Contains(out, "导入场景：成功 3 个") || !strings.Contains(out, "importedCount") {
		t.Fatalf("写入失败时日志应带完整条目作兜底证据: %s", out)
	}
}

func TestMaskSQLSecrets(t *testing.T) {
	secret := "sk-live-abcdef1234567890"
	masked := maskSQLSecrets("UPDATE provider SET credential='" + secret + "' WHERE id=1")
	if strings.Contains(masked, secret) || !strings.Contains(masked, "credential") || !strings.Contains(masked, "id=1") {
		t.Fatalf("涉及敏感列时应遮蔽字符串字面量并保留语句结构: %s", masked)
	}
	hash := "$2a$10$abcdefghijklmnopqrstuv"
	if m := maskSQLSecrets("UPDATE admin_user SET password_hash = '" + hash + "'"); strings.Contains(m, hash) {
		t.Fatalf("哈希未遮蔽: %s", m)
	}
	plain := "SELECT * FROM scene WHERE scene_code = 'greeting-bot-v2'"
	if got := maskSQLSecrets(plain); got != plain {
		t.Fatalf("不涉及敏感列的语句应原样保留: %s", got)
	}
}

func TestSQLConsole_AuditDoesNotStoreSecretLiterals(t *testing.T) {
	rec := &fakeRecorder{}
	u := NewSQLConsoleUsecase(fakeSQLConsole{}).WithAudit(rec)
	_, _ = u.Exec(context.Background(), "UPDATE provider SET credential='sk-live-abcdef1234567890'")
	if sql, _ := rec.entries[0].Detail["sql"].(string); strings.Contains(sql, "sk-live-abcdef1234567890") {
		t.Fatalf("审计 detail 含凭据明文: %s", sql)
	}
}

type failingProviders struct{ port.ProviderRepository }

func (failingProviders) List(context.Context) ([]domain.Provider, error) { return nil, nil }
func (failingProviders) Create(context.Context, *domain.Provider) (*domain.Provider, error) {
	return nil, errors.New("boom")
}

func TestImportProviders_FailureMarksAuditFailed(t *testing.T) {
	rec := &fakeRecorder{}
	u := NewProviderUsecase(failingProviders{}, nil, nil).WithAudit(rec)
	data := &TransferData{Version: TransferVersion, Providers: []TransferProvider{{Name: "p", Type: "openai_compatible", BaseURL: "https://a.com/v1"}}}
	if _, err := u.ImportProviders(context.Background(), data); err == nil {
		t.Fatal("应返回导入错误")
	}
	if len(rec.entries) != 1 || !rec.entries[0].Failed {
		t.Fatalf("导入失败的汇总必须标记为失败: %+v", rec.entries)
	}
}

func TestRevealProviderCredential_RecordsAuditWithoutSecret(t *testing.T) {
	rec := &fakeRecorder{}
	u := NewProviderUsecase(secretProviders{}, nil, nil).WithAudit(rec)
	p, err := u.RevealCredential(context.Background(), 1)
	if err != nil || p.Credential != "sk-live-secret" {
		t.Fatalf("应返回凭证: %v %+v", err, p)
	}
	if len(rec.entries) != 1 || rec.entries[0].Action != audit.ActionProviderRevealCredential || rec.entries[0].TargetID != "1" {
		t.Fatalf("应记录一条查看凭证审计: %+v", rec.entries)
	}
	if strings.Contains(rec.entries[0].Summary, "sk-live-secret") || strings.Contains(fmt.Sprint(rec.entries[0].Detail), "sk-live-secret") {
		t.Fatal("审计不得含凭证明文")
	}
}

type secretProviders struct{ port.ProviderRepository }

func (secretProviders) Get(context.Context, int64) (*domain.Provider, error) {
	return &domain.Provider{ID: 1, Name: "百炼", Credential: "sk-live-secret"}, nil
}
