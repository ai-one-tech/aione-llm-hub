package repository

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"aione-llm-hub/server/internal/pkg/reqctx"
)

func TestSetPassword_SelfVsReset(t *testing.T) {
	pool := testPool(t)
	repo := NewAdminUserRepository(pool)
	sfx := fmt.Sprint(time.Now().UnixNano())
	base := reqctx.WithSource(reqctx.WithOperator(context.Background(), "root"), "http")
	u, err := repo.Create(base, "pw-"+sfx, "u", "hash-secret-value", "t", false)
	if err != nil {
		t.Fatal(err)
	}

	count := func(action string) (n int, detail string) {
		rows, _ := pool.Query(context.Background(), "SELECT detail::text FROM audit_log WHERE action=$1 AND target_id=$2", action, idStr(u.ID))
		defer rows.Close()
		for rows.Next() {
			n++
			_ = rows.Scan(&detail)
		}
		return
	}

	// 他人重置
	if err := repo.SetPassword(reqctx.WithOperatorID(base, u.ID+1), u.ID, "new-hash-1"); err != nil {
		t.Fatal(err)
	}
	// 本人修改
	if err := repo.SetPassword(reqctx.WithOperatorID(base, u.ID), u.ID, "new-hash-2"); err != nil {
		t.Fatal(err)
	}
	if n, d := count("user.reset_password"); n != 1 || strings.Contains(d, "new-hash") {
		t.Fatalf("reset_password n=%d detail=%s", n, d)
	}
	if n, d := count("auth.change_password"); n != 1 || strings.Contains(d, "new-hash") {
		t.Fatalf("change_password n=%d detail=%s", n, d)
	}
}

func TestSetUserWorkspaces_SingleEntry(t *testing.T) {
	pool := testPool(t)
	ctx, ws := auditTestCtx(t)
	_, ws2 := auditTestCtx(t)
	users := NewAdminUserRepository(pool)
	u, err := users.Create(ctx, fmt.Sprint("ws-", time.Now().UnixNano()), "u", "h", "t", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := NewMembershipRepository(pool).SetUserWorkspaces(ctx, u.ID, []int64{ws, ws2}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM audit_log WHERE action='user.set_workspaces' AND target_id=$1", idStr(u.ID)).Scan(&n); err != nil || n != 1 {
		t.Fatalf("应只有一条汇总: n=%d err=%v", n, err)
	}
}
