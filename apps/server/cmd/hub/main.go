// Command hub 是 AiOne LLM Hub 的入口，同时也是组合根：在此手动装配依赖。
//
//	@title			AiOne LLM Hub API
//	@version		0.1
//	@description	AiOne LLM Hub 管理端与调用入口 API
//	@BasePath		/
//
//	@securityDefinitions.apikey	BearerAuth
//	@in						header
//	@name					Authorization
//	@description				格式：Bearer <API Key>
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	_ "aione-llm-hub/server/docs" // swag 生成的 OpenAPI 文档

	"aione-llm-hub/server/internal/adapter/cache"
	apihttp "aione-llm-hub/server/internal/adapter/http"
	"aione-llm-hub/server/internal/adapter/provider"
	"aione-llm-hub/server/internal/adapter/repository"
	"aione-llm-hub/server/internal/infra/config"
	"aione-llm-hub/server/internal/infra/db"
	"aione-llm-hub/server/internal/infra/logger"
	"aione-llm-hub/server/internal/infra/runtimecfg"
	"aione-llm-hub/server/internal/infra/worker"
	"aione-llm-hub/server/internal/usecase/admin"
	"aione-llm-hub/server/internal/usecase/eval"
	"aione-llm-hub/server/internal/usecase/gateway"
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
	rt := runtimecfg.New(cfg)
	slog.Info("配置已加载", "config", cfg)
	if cfg.IsProdLike() {
		slog.Warn("当前运行在生产类环境", "env", cfg.Env)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := db.CheckMigrated(cfg.DatabaseURL, cfg.MigrationsDir); err != nil {
		return err
	}

	pool, err := db.NewPool(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()

	adminUserRepo := repository.NewAdminUserRepository(pool)
	authUC := admin.NewAuthUsecase(adminUserRepo)
	userUC := admin.NewUserUsecase(adminUserRepo)
	// 首次启动（用户表为空）自动创建初始管理员，随机密码仅在此处输出一次
	// local-dev 使用固定开发密码 admin123，其余环境生成随机密码
	fixedPw := ""
	if cfg.Env == config.EnvLocalDev {
		fixedPw = "admin123"
	}
	if pw, created, err := authUC.EnsureBootstrap(ctx, fixedPw); err != nil {
		return err
	} else if created && fixedPw == "" {
		slog.Warn("已创建初始管理员，请登录后立即修改密码（此密码只显示这一次）",
			"username", admin.BootstrapUsername, "password", pw)
	}

	// 依赖装配：repository -> usecase -> http
	workspaceRepo := repository.NewWorkspaceRepository(pool)
	workspaceUC := admin.NewWorkspaceUsecase(workspaceRepo)

	sceneRepo := repository.NewSceneRepository(pool)
	sceneCache := cache.NewSceneCache(sceneRepo, 60*time.Second)
	// 供应商/模型变更后清空全部 Scene 缓存
	providerUC := admin.NewProviderUsecase(
		repository.NewProviderRepository(pool), repository.NewModelRepository(pool), sceneCache.InvalidateAll)
	providerUC.SetModelLister(provider.NewFactory())
	providerUC.SetProviderFactory(provider.NewFactory())
	sceneUC := admin.NewSceneUsecase(sceneRepo, sceneCache)
	apiKeyRepo := repository.NewApiKeyRepository(pool)
	apiKeyCache := cache.NewApiKeyCache(apiKeyRepo, 60*time.Second)
	apiKeyUC := admin.NewApiKeyUsecase(apiKeyRepo, apiKeyCache)
	playgroundUC := admin.NewPlaygroundUsecase(repository.NewPlaygroundRepository(pool))

	// 后台任务使用独立 context：HTTP 停机完成后才停止，使日志队列有机会刷出。
	// defer 顺序：本 defer 晚于 pool.Close 注册，因此先执行（先刷日志，再关连接池）。
	workerCtx, stopWorkers := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	runWorker := func(f func(context.Context)) {
		wg.Add(1)
		go func() { defer wg.Done(); f(workerCtx) }()
	}
	defer func() { stopWorkers(); wg.Wait() }()

	lastUsed := worker.NewLastUsedTracker(apiKeyRepo, 10*time.Second)
	runWorker(lastUsed.Run)

	// 日志分区：启动时同步确保今天及未来分区存在，否则网关写日志会失败
	partitions := repository.NewPartitionManager(pool)
	partitionJob := worker.NewPartitionJob(partitions, rt.RetentionDays)
	if err := partitions.EnsureRange(ctx, time.Now(), time.Now().AddDate(0, 0, 3)); err != nil {
		return err
	}
	if err := partitionJob.RunOnce(ctx); err != nil {
		slog.Error("日志分区清理失败", "err", err)
	}
	runWorker(partitionJob.Run)

	callLogRepo := repository.NewCallLogRepository(pool)
	callLogWorker := worker.NewCallLogWorker(callLogRepo, partitions, cfg.LogQueueSize)
	runWorker(callLogWorker.Run)
	callLogUC := admin.NewCallLogUsecase(callLogRepo)
	usageUC := admin.NewUsageUsecase(repository.NewUsageRepository(pool))

	settingsUC := admin.NewSettingsUsecase(cfg.Settings)
	settingsUC.SetApplier(rt.Apply)
	settingsUC.SetDBPinger(db.Ping)

	gatewaySvc := gateway.NewService(
		gateway.NewAuthenticator(apiKeyCache, lastUsed), sceneCache, sceneRepo,
		provider.NewFactory(), callLogWorker)

	// 评测：独立执行器，不经网关、不写调用日志与用量
	evalLimits := eval.Limits{
		MaxItems: cfg.EvalMaxItems, MaxConcurrency: cfg.EvalMaxConcurrency,
		MaxCalls: cfg.EvalMaxCalls, MaxCandidates: cfg.EvalMaxCandidates,
	}
	evalDatasetRepo := repository.NewEvalDatasetRepository(pool)
	evalTaskRepo := repository.NewEvalTaskRepository(pool)
	evalResultRepo := repository.NewEvalResultRepository(pool)
	evalLogs := repository.NewEvalLogSource(pool)
	evalDatasetUC := eval.NewDatasetUsecase(evalDatasetRepo, sceneRepo, evalLogs, cfg.EvalMaxItems)
	evalTaskUC := eval.NewTaskUsecase(evalTaskRepo, evalDatasetRepo, sceneRepo, evalLimits)
	evalReportUC := eval.NewReportUsecase(evalTaskRepo, evalDatasetRepo, evalResultRepo, admin.NewSceneVersionPublisher(sceneUC))
	evalInvoker := eval.NewModelInvoker(repository.NewModelRepository(pool), repository.NewProviderRepository(pool), provider.NewFactory())
	evalRunner := eval.NewRunner(evalTaskRepo, evalDatasetRepo, evalResultRepo, repository.NewEvalLeaseRepository(pool), evalLogs, evalInvoker, evalLimits)
	runWorker(worker.NewEvalScheduler(repository.NewEvalLeaseRepository(pool), evalRunner).Run)

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: apihttp.NewRouter(apihttp.Deps{
			Env:            cfg.Env,
			SwaggerEnabled: cfg.SwaggerEnabled,
			Workspace:      workspaceUC,
			Auth:           authUC,
			User:           userUC,
			Provider:       providerUC,
			Scene:          sceneUC,
			ApiKey:         apiKeyUC,
			Playground:     playgroundUC,
			CallLog:        callLogUC,
			Usage:          usageUC,
			Settings:       settingsUC,
			EvalDataset:    evalDatasetUC,
			EvalTask:       evalTaskUC,
			EvalReport:     evalReportUC,
			Gateway:        gatewaySvc,
			MaxBodyBytes:   rt.MaxBodyBytes,
			WebDistDir:     cfg.WebDistDir,
			SessionSecret:  cfg.SessionSecret,
			SessionTTL:     rt.SessionTTL,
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
