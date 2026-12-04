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
