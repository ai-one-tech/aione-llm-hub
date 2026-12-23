package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/pkg/reqctx"
)

func auditCount(t *testing.T, ctx context.Context, action string) int {
	t.Helper()
	pool := testPool(t)
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM audit_log WHERE action = $1", action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRecordAudit_RollsBackWithBusiness(t *testing.T) {
	pool := testPool(t)
	ctx := reqctx.WithOperator(context.Background(), "tester")
	const action = "test.rollback"
	before := auditCount(t, ctx, action)

	boom := errors.New("业务失败")
	err := withTx(ctx, pool, func(q *sqlc.Queries) error {
		if err := recordAudit(ctx, q, audit.Entry{Action: action, Summary: "x"}); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("want boom, got %v", err)
	}
	if got := auditCount(t, ctx, action); got != before {
		t.Fatalf("回滚后不应有审计行: before=%d after=%d", before, got)
	}
}

func TestRecordAudit_RedactsDetail(t *testing.T) {
	pool := testPool(t)
	ctx := reqctx.WithOperator(context.Background(), "tester")
	repo := NewAuditRepository(pool)
	if err := repo.Record(ctx, audit.Entry{Action: "test.redact", Summary: "x", Detail: map[string]any{"password": "p@ss", "name": "n"}}); err != nil {
		t.Fatal(err)
	}
	var detail string
	if err := pool.QueryRow(ctx, "SELECT detail::text FROM audit_log WHERE action='test.redact' ORDER BY id DESC LIMIT 1").Scan(&detail); err != nil {
		t.Fatal(err)
	}
	if want := "p@ss"; contains(detail, want) {
		t.Fatalf("detail 含明文: %s", detail)
	}
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }

func TestAuditLog_UpdateDeleteForbidden(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	if err := NewAuditRepository(pool).Record(ctx, audit.Entry{Action: "test.immutable", Summary: "x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE audit_log SET summary='y' WHERE action='test.immutable'"); err == nil {
		t.Fatal("UPDATE 应被拒绝")
	}
	if _, err := pool.Exec(ctx, "DELETE FROM audit_log WHERE action='test.immutable'"); err == nil {
		t.Fatal("DELETE 应被拒绝")
	}
}

func TestPurge_RemovesOnlyOldRows(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	repo := NewAuditRepository(pool)
	_ = repo.Record(ctx, audit.Entry{Action: "test.purge_old", Summary: "old"})
	_ = repo.Record(ctx, audit.Entry{Action: "test.purge_new", Summary: "new"})
	// 触发器禁止 UPDATE，只能在放行 GUC 下改时间来造旧数据
	tx, _ := pool.Begin(ctx)
	_, _ = tx.Exec(ctx, "SELECT set_config('app.audit_purge','on',true)")
	_, err := tx.Exec(ctx, "UPDATE audit_log SET created_at = now() - interval '400 days' WHERE action='test.purge_old'")
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)

	n, err := repo.Purge(ctx, time.Now().AddDate(0, 0, -365))
	if err != nil || n < 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if auditCount(t, ctx, "test.purge_old") != 0 || auditCount(t, ctx, "test.purge_new") != 1 {
		t.Fatal("清理范围错误")
	}
}
