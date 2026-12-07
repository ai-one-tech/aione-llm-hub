package repository

import (
	"context"
	"testing"
	"time"
)

func TestSQLConsoleExec(t *testing.T) {
	repo := NewSQLConsoleRepository(testPool(t), 5*time.Second)
	ctx := context.Background()

	res, err := repo.Exec(ctx, "SELECT 1 AS a, true AS b, NULL::text AS c, 1.50::numeric AS d", 10)
	if err != nil {
		t.Fatal(err)
	}
	row := res.Rows[0]
	if *row[0] != "1" || *row[1] != "true" || row[2] != nil || *row[3] != "1.50" {
		t.Fatalf("unexpected row: %v", row)
	}

	res, err = repo.Exec(ctx, "SELECT generate_series(1, 5)", 3)
	if err != nil || !res.Truncated || len(res.Rows) != 3 {
		t.Fatalf("truncate: %+v %v", res, err)
	}

	if _, err = repo.Exec(ctx, "SELECT * FROM no_such_table", 10); err == nil {
		t.Fatal("expected error")
	}
}

func TestSQLConsoleCancel(t *testing.T) {
	repo := NewSQLConsoleRepository(testPool(t), 30*time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	start := time.Now()
	if _, err := repo.Exec(ctx, "SELECT pg_sleep(20)", 10); err == nil {
		t.Fatal("期望取消后返回错误")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("取消未及时生效: %v", d)
	}
}
