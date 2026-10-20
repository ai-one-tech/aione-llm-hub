package repository

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/infra/db/sqlc"
)

// 集成测试：需设置 TEST_DATABASE_URL（已执行迁移的库），否则跳过。
func testPool(t *testing.T) *pgxpool.Pool {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("未设置 TEST_DATABASE_URL，跳过集成测试")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestWithWorkspaceSetsContext(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	var got *int64
	err := withWorkspace(ctx, pool, 42, func(q *sqlc.Queries) error {
		return pool.QueryRow(ctx, "SELECT 1").Scan(new(int)) // 保证 pool 可用
	})
	if err != nil {
		t.Fatal(err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT set_config('app.workspace_id', '42', true)"); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, "SELECT app_current_workspace()").Scan(&got); err != nil || got == nil || *got != 42 {
		t.Fatalf("事务内应为 42: %v %v", got, err)
	}
	_ = tx.Rollback(ctx)

	// 事务外（新连接）未设置上下文，应为 NULL
	var out *int64
	if err := pool.QueryRow(ctx, "SELECT app_current_workspace()").Scan(&out); err != nil && err != pgx.ErrNoRows {
		t.Fatal(err)
	}
	if out != nil {
		t.Fatalf("未设置上下文应为 NULL，得到 %v", *out)
	}
}
