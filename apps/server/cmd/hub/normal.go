package main

import (
	"context"
	"log/slog"

	"aione-llm-hub/server/internal/infra/config"
	"aione-llm-hub/server/internal/infra/db"
	"aione-llm-hub/server/internal/infra/runtimecfg"
)

// startNormal 正常模式启动：（可选）自动迁移 → 校验迁移版本 → 建池 → 装配。
func startNormal(ctx context.Context, cfg *config.Config, rt *runtimecfg.Runtime) (*App, error) {
	if cfg.AutoMigrate {
		slog.Info("AUTO_MIGRATE 已开启，执行数据库迁移")
		if err := db.MigrateUp(cfg.DatabaseURL, cfg.MigrationsDir); err != nil {
			return nil, err
		}
	}
	if err := db.CheckMigrated(cfg.DatabaseURL, cfg.MigrationsDir); err != nil {
		return nil, err
	}
	pool, err := db.NewPool(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return nil, err
	}
	app, err := buildApp(ctx, cfg, rt, pool, cfg.SessionSecret)
	if err != nil {
		pool.Close()
		return nil, err
	}
	return app, nil
}
