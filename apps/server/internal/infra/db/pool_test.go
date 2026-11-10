package db

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPoolSnapshotWithoutConnections(t *testing.T) {
	cfg, err := pgxpool.ParseConfig("postgres://u:p@127.0.0.1:1/db")
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 10
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg) // 懒连接：不会真正连库
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := PoolSnapshot(pool)
	if s.Max != 10 || s.Acquired != 0 || s.UsagePercent != 0 {
		t.Fatalf("快照错误: %+v", s)
	}
}
