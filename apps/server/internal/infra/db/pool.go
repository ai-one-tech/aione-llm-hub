// Package db 负责 pgxpool 初始化；sqlc 生成代码位于 db/sqlc。
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
)

// NewPool 创建连接池并做一次连通性检查。
func NewPool(ctx context.Context, url string, maxConns int32) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("解析 DATABASE_URL 失败: %w", err)
	}
	cfg.MaxConns = maxConns
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("数据库连接失败: %w", err)
	}
	return pool, nil
}

// Ping 用一次性连接检查连接串是否可连通（5 秒超时），不影响现有连接池。
func Ping(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	return conn.Ping(ctx)
}

// PoolSnapshot 读取连接池的实时统计（廉价，可频繁调用）。
func PoolSnapshot(pool *pgxpool.Pool) domain.DBPoolSnapshot {
	st := pool.Stat()
	out := domain.DBPoolSnapshot{
		Acquired: st.AcquiredConns(), Idle: st.IdleConns(), Max: st.MaxConns(),
		WaitCount: st.EmptyAcquireCount(), WaitDuration: st.EmptyAcquireWaitTime().Milliseconds(),
	}
	if out.Max > 0 {
		out.UsagePercent = float64(out.Acquired) * 100 / float64(out.Max)
	}
	return out
}
