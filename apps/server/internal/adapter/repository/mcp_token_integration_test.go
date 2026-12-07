package repository

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/reqctx"
)

// MCP 令牌：创建、按哈希跨空间反查、启停、删除、按工作空间隔离。需 TEST_DATABASE_URL（已执行到 000026）。
func TestMcpTokenRepository(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	sfx := fmt.Sprint(time.Now().UnixNano())

	bypass := func(sql string, args ...any) (id int64) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		_, _ = tx.Exec(ctx, "SELECT set_config('app.rls_bypass', 'on', true)")
		if err := tx.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		_ = tx.Commit(ctx)
		return id
	}
	wsA := bypass(`INSERT INTO workspace (code, name, created_by) VALUES ($1, 'a', 't') RETURNING id`, "mcpa-"+sfx)
	wsB := bypass(`INSERT INTO workspace (code, name, created_by) VALUES ($1, 'b', 't') RETURNING id`, "mcpb-"+sfx)
	user := bypass(`INSERT INTO admin_user (username, display_name, password_hash, created_by) VALUES ($1, 'u', 'h', 't') RETURNING id`, "mcpu-"+sfx)
	t.Cleanup(func() {
		tx, _ := pool.Begin(ctx)
		defer tx.Rollback(ctx)
		_, _ = tx.Exec(ctx, "SELECT set_config('app.rls_bypass', 'on', true)")
		_, _ = tx.Exec(ctx, `DELETE FROM mcp_token WHERE user_id = $1`, user)
		_, _ = tx.Exec(ctx, `DELETE FROM admin_user WHERE id = $1`, user)
		_, _ = tx.Exec(ctx, `DELETE FROM workspace WHERE id IN ($1, $2)`, wsA, wsB)
		_ = tx.Commit(ctx)
	})
	ctxA := reqctx.WithWorkspace(ctx, wsA)
	ctxB := reqctx.WithWorkspace(ctx, wsB)

	repo := NewMcpTokenRepository(pool)
	exp := time.Now().Add(time.Hour)
	tok, err := repo.Create(ctxA, &domain.McpToken{UserID: user, Name: "ci", TokenPrefix: "mcp_ab12cd", ExpireAt: &exp, CreatedBy: "t", Enc: "enc-blob"}, "hash-"+sfx)
	if err != nil {
		t.Fatal(err)
	}
	if tok.WorkspaceID != wsA || tok.Status != domain.StatusActive || tok.ExpireAt == nil {
		t.Fatalf("create: %+v", tok)
	}
	if g, err := repo.Get(ctxA, tok.ID); err != nil || g.Enc != "enc-blob" {
		t.Fatalf("密文往返: %+v %v", g, err)
	}
	if legacy, err := repo.Create(ctxA, &domain.McpToken{UserID: user, Name: "legacy", TokenPrefix: "mcp_old", CreatedBy: "t"}, "legacy-"+sfx); err != nil || legacy.Enc != "" {
		t.Fatalf("无密文的旧令牌应为空串: %+v %v", legacy, err)
	}
	if _, err := repo.Create(ctxA, &domain.McpToken{UserID: user, Name: "dup", TokenPrefix: "mcp_x", CreatedBy: "t"}, "hash-"+sfx); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("重复哈希应冲突: %v", err)
	}

	got, err := repo.FindByHash(ctx, "hash-"+sfx) // 无工作空间上下文，跨空间反查
	if err != nil || got.ID != tok.ID || got.WorkspaceID != wsA {
		t.Fatalf("FindByHash: %+v %v", got, err)
	}
	if _, err := repo.FindByHash(ctx, "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("未知哈希: %v", err)
	}

	if items, err := repo.List(ctxA); err != nil || len(items) != 2 {
		t.Fatalf("A 列表: %v %v", items, err)
	}
	if items, _ := repo.List(ctxB); len(items) != 0 {
		t.Fatalf("B 不应看到 A 的令牌: %v", items)
	}
	if _, err := repo.Get(ctxB, tok.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("跨空间 Get: %v", err)
	}
	if err := repo.SetStatus(ctxB, tok.ID, domain.StatusDisabled); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("跨空间启停: %v", err)
	}

	if err := repo.SetStatus(ctxA, tok.ID, domain.StatusDisabled); err != nil {
		t.Fatal(err)
	}
	if g, _ := repo.Get(ctxA, tok.ID); g.Status != domain.StatusDisabled {
		t.Fatalf("状态: %+v", g)
	}
	at := time.Now()
	if err := repo.Touch(ctx, tok.ID, at); err != nil {
		t.Fatal(err)
	}
	if g, _ := repo.Get(ctxA, tok.ID); g.LastUsedAt == nil {
		t.Fatal("last_used_at 未更新")
	}

	if err := repo.Delete(ctxA, tok.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(ctxA, tok.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("重复删除: %v", err)
	}
	if _, err := repo.FindByHash(ctx, "hash-"+sfx); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("删除后反查: %v", err)
	}
}
