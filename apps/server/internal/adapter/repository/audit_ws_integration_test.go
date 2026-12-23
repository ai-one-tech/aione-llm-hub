package repository

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/reqctx"
)

// 为审计测试准备一个独立工作空间，返回带操作人与空间的 ctx。
func auditTestCtx(t *testing.T) (context.Context, int64) {
	t.Helper()
	pool := testPool(t)
	ctx := context.Background()
	sfx := fmt.Sprint(time.Now().UnixNano())
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, _ = tx.Exec(ctx, "SELECT set_config('app.rls_bypass', 'on', true)")
	var ws int64
	if err := tx.QueryRow(ctx, `INSERT INTO workspace (code, name, created_by) VALUES ($1, 'audit', 't') RETURNING id`, "audit-"+sfx).Scan(&ws); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return reqctx.WithSource(reqctx.WithWorkspace(reqctx.WithOperator(ctx, "tester"), ws), "http"), ws
}

func auditRows(t *testing.T, action string, ws int64) []string {
	t.Helper()
	pool := testPool(t)
	rows, err := pool.Query(context.Background(), "SELECT summary || ' ' || detail::text FROM audit_log WHERE action=$1 AND workspace_id=$2 ORDER BY id", action, ws)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		out = append(out, s)
	}
	return out
}

func TestProviderUpdate_AuditNoSecret(t *testing.T) {
	ctx, ws := auditTestCtx(t)
	repo := NewProviderRepository(testPool(t))
	p, err := repo.Create(ctx, &domain.Provider{Name: "p1", Type: "openai", BaseURL: "http://x", Credential: "sk-old-secret", CreatedBy: "t"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Update(ctx, p.ID, "p1", "http://x", "sk-new-secret"); err != nil {
		t.Fatal(err)
	}
	rows := auditRows(t, "provider.update", ws)
	if len(rows) != 1 {
		t.Fatalf("want 1 provider.update, got %d", len(rows))
	}
	for _, r := range append(rows, auditRows(t, "provider.create", ws)...) {
		if strings.Contains(r, "sk-old-secret") || strings.Contains(r, "sk-new-secret") {
			t.Fatalf("审计内容含凭据明文: %s", r)
		}
	}
}

func TestDeleteProvider_SingleSummaryEntry(t *testing.T) {
	ctx, ws := auditTestCtx(t)
	pool := testPool(t)
	prepo, mrepo := NewProviderRepository(pool), NewModelRepository(pool)
	p, err := prepo.Create(ctx, &domain.Provider{Name: "p2", Type: "openai", BaseURL: "http://x", Credential: "c", CreatedBy: "t"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if _, err := mrepo.Create(ctx, &domain.Model{ProviderID: p.ID, Name: fmt.Sprint("m", i), ModelID: fmt.Sprint("m", i), CreatedBy: "t", Capabilities: []string{}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := prepo.Delete(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	rows := auditRows(t, "provider.delete", ws)
	if len(rows) != 1 || !strings.Contains(rows[0], `"modelsDeleted": 3`) {
		t.Fatalf("应只有一条汇总且 modelsDeleted=3: %v", rows)
	}
	if got := auditRows(t, "model.delete", ws); len(got) != 0 {
		t.Fatalf("不应逐个模型记录: %v", got)
	}
}

func TestApiKeyCreate_AuditNoPlaintext(t *testing.T) {
	ctx, ws := auditTestCtx(t)
	repo := NewApiKeyRepository(testPool(t))
	if _, err := repo.Create(ctx, &domain.ApiKey{Name: "k1", Key: "gw_plaintext_value", CreatedBy: "t"}); err != nil {
		t.Fatal(err)
	}
	rows := auditRows(t, "api_key.create", ws)
	if len(rows) != 1 || strings.Contains(rows[0], "gw_plaintext_value") {
		t.Fatalf("api_key.create 应恰有一条且不含明文: %v", rows)
	}
}

func TestActivateSceneVersion_SingleAuditEntry(t *testing.T) {
	ctx, ws := auditTestCtx(t)
	pool := testPool(t)
	prov, err := NewProviderRepository(pool).Create(ctx, &domain.Provider{Name: "sp", Type: "openai", BaseURL: "http://x", Credential: "c", CreatedBy: "t"})
	if err != nil {
		t.Fatal(err)
	}
	model, err := NewModelRepository(pool).Create(ctx, &domain.Model{ProviderID: prov.ID, Name: "m", ModelID: "m", CreatedBy: "t", Capabilities: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	repo := NewSceneRepository(pool)
	sc, err := repo.Create(ctx, &domain.Scene{Code: fmt.Sprint("sc-", time.Now().UnixNano()), Name: "s", TaskType: "chat", CreatedBy: "t"})
	if err != nil {
		t.Fatal(err)
	}
	v, err := repo.CreateVersion(ctx, sc.ID, &domain.SceneVersion{ModelID: model.ID, TimeoutMS: 1000, CreatedBy: "t"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Activate(ctx, sc.ID, v.ID, "tester"); err != nil {
		t.Fatal(err)
	}
	rows := auditRows(t, "scene_version.activate", ws)
	if len(rows) != 1 || !strings.Contains(rows[0], fmt.Sprintf(`"toVersionId": %d`, v.ID)) {
		t.Fatalf("激活应恰有一条且含 toVersionId: %v", rows)
	}
}
