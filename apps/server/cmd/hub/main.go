// Command hub 是 aione LLM Hub 的入口，同时也是组合根：在此手动装配依赖。
//
//	@title			aione LLM Hub API
//	@version		0.1
//	@description	aione LLM Hub 管理端与调用入口 API
//	@BasePath		/
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "aione-llm-hub/server/docs" // swag 生成的 OpenAPI 文档

	"aione-llm-hub/server/internal/adapter/cache"
	apihttp "aione-llm-hub/server/internal/adapter/http"
	"aione-llm-hub/server/internal/adapter/repository"
	"aione-llm-hub/server/internal/infra/config"
	"aione-llm-hub/server/internal/infra/db"
	"aione-llm-hub/server/internal/infra/logger"
	"aione-llm-hub/server/internal/usecase/admin"
)

func main() {
	if err := run(); err != nil {
		slog.Error("启动失败", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger.Init(cfg.LogLevel)
	slog.Info("配置已加载", "config", cfg)
	if cfg.IsProdLike() {
		slog.Warn("当前运行在生产类环境", "env", cfg.Env)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := db.CheckMigrated(cfg.DatabaseURL, cfg.MigrationsDir); err != nil {
		return err
	}
	accounts := make([]admin.Account, 0, len(cfg.AdminAccounts))
	for _, a := range cfg.AdminAccounts {
		accounts = append(accounts, admin.Account{Username: a.Username, PasswordHash: a.PasswordHash})
	}
	authUC, err := admin.NewAuthUsecase(accounts)
	if err != nil {
		return err
	}

	pool, err := db.NewPool(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()

	// 依赖装配：repository -> usecase -> http
	workspaceRepo := repository.NewWorkspaceRepository(pool)
	workspaceUC := admin.NewWorkspaceUsecase(workspaceRepo)

	sceneRepo := repository.NewSceneRepository(pool)
	sceneCache := cache.NewSceneCache(sceneRepo, 60*time.Second)
	// 供应商/模型变更后清空全部 Scene 缓存
	providerUC := admin.NewProviderUsecase(
		repository.NewProviderRepository(pool), repository.NewModelRepository(pool), sceneCache.InvalidateAll)
	sceneUC := admin.NewSceneUsecase(sceneRepo, sceneCache)

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: apihttp.NewRouter(apihttp.Deps{
			Env:            cfg.Env,
			SwaggerEnabled: cfg.SwaggerEnabled,
			Workspace:      workspaceUC,
			Auth:           authUC,
			Provider:       providerUC,
			Scene:          sceneUC,
			SessionSecret:  cfg.SessionSecret,
			SessionTTL:     time.Duration(cfg.SessionTTLHours) * time.Hour,
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("HTTP 服务启动", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("收到退出信号，开始优雅停机")
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
