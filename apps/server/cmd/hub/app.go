package main

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"aione-llm-hub/server/internal/adapter/cache"
	apihttp "aione-llm-hub/server/internal/adapter/http"
	"aione-llm-hub/server/internal/adapter/mcp"
	"aione-llm-hub/server/internal/adapter/provider"
	"aione-llm-hub/server/internal/adapter/repository"
	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/config"
	"aione-llm-hub/server/internal/infra/db"
	"aione-llm-hub/server/internal/infra/mailer"
	"aione-llm-hub/server/internal/infra/metrics"
	"aione-llm-hub/server/internal/infra/runtimecfg"
	"aione-llm-hub/server/internal/infra/worker"
	"aione-llm-hub/server/internal/pkg/session"
	"aione-llm-hub/server/internal/usecase/admin"
	"aione-llm-hub/server/internal/usecase/eval"
	"aione-llm-hub/server/internal/usecase/gateway"

	"github.com/jackc/pgx/v5/pgxpool"
)

// App 正常模式下装配完成的应用：完整路由与停止函数。
type App struct {
	Handler http.Handler
	stop    func()
}

// Stop 先停后台任务并等待（使日志队列刷出），再关闭连接池。
func (a *App) Stop() { a.stop() }

// buildApp 基于已连通的连接池装配全部依赖并启动后台任务（组合根）。
// 失败时已启动的后台任务会被停止；连接池由调用方关闭。
// sessionSecret 单独传入：安装向导在进程内切换时，密钥由向导生成而非来自启动配置。
func buildApp(ctx context.Context, cfg *config.Config, rt *runtimecfg.Runtime, pool *pgxpool.Pool, sessionSecret string) (*App, error) {
	// SQL 控制台使用独立小连接池：长查询只占用自己的连接，不挤占业务连接池
	sqlPool, err := newSQLConsolePool(ctx, pool)
	if err != nil {
		return nil, err
	}
	adminUserRepo := repository.NewAdminUserRepository(pool)
	auditRepo := repository.NewAuditRepository(pool)
	authUC := admin.NewAuthUsecase(adminUserRepo).WithAudit(auditRepo)
	userUC := admin.NewUserUsecase(adminUserRepo)
	// 首次启动（用户表为空）自动创建初始管理员，随机密码仅在此处输出一次
	// local-dev 使用固定开发密码 admin123，其余环境生成随机密码
	fixedPw := ""
	if cfg.Env == config.EnvLocalDev {
		fixedPw = "admin123"
	}
	if pw, created, err := authUC.EnsureBootstrap(ctx, fixedPw); err != nil {
		return nil, err
	} else if created && fixedPw == "" {
		slog.Warn("已创建初始管理员，请登录后立即修改密码（此密码只显示这一次）",
			"username", admin.BootstrapUsername, "password", pw)
	}

	// 依赖装配：repository -> usecase -> http
	workspaceRepo := repository.NewWorkspaceRepository(pool)
	workspaceUC := admin.NewWorkspaceUsecase(workspaceRepo)
	membershipUC := admin.NewMembershipUsecase(repository.NewMembershipRepository(pool), adminUserRepo, workspaceRepo)

	sceneRepo := repository.NewSceneRepository(pool)
	sceneCache := cache.NewSceneCache(sceneRepo, 60*time.Second)
	// 供应商/模型变更后清空全部 Scene 缓存
	providerRepo, modelRepo := repository.NewProviderRepository(pool), repository.NewModelRepository(pool)
	providerUC := admin.NewProviderUsecase(providerRepo, modelRepo, sceneCache.InvalidateAll).WithAudit(auditRepo)
	providerUC.SetModelLister(provider.NewFactory())
	providerUC.SetProviderFactory(provider.NewFactory())
	sceneUC := admin.NewSceneUsecase(sceneRepo, sceneCache).WithAudit(auditRepo)
	sceneUC.SetModelResolver(providerRepo, modelRepo)
	apiKeyRepo := repository.NewApiKeyRepository(pool)
	apiKeyCache := cache.NewApiKeyCache(apiKeyRepo, 60*time.Second)
	apiKeyUC := admin.NewApiKeyUsecase(apiKeyRepo, apiKeyCache)
	apiKeyUC.SetSceneLister(sceneRepo)
	playgroundUC := admin.NewPlaygroundUsecase(repository.NewPlaygroundRepository(pool))

	// 后台任务使用独立 context：HTTP 停机完成后才停止，使日志队列有机会刷出。
	// Stop 的顺序：先停 worker 并等待（先刷日志），再关连接池。
	workerCtx, stopWorkers := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	runWorker := func(f func(context.Context)) {
		wg.Add(1)
		go func() { defer wg.Done(); f(workerCtx) }()
	}
	stopAll := func() { stopWorkers(); wg.Wait() }

	lastUsed := worker.NewLastUsedTracker(apiKeyRepo, 10*time.Second)
	runWorker(lastUsed.Run)

	// 日志分区：启动时同步确保今天及未来分区存在，否则网关写日志会失败
	partitions := repository.NewPartitionManager(pool)
	partitionJob := worker.NewPartitionJob(partitions, rt.RetentionDays)
	if err := partitions.EnsureRange(ctx, time.Now(), time.Now().AddDate(0, 0, 3)); err != nil {
		stopAll()
		return nil, err
	}
	if err := partitionJob.RunOnce(ctx); err != nil {
		slog.Error("日志分区清理失败", "err", err)
	}
	runWorker(partitionJob.Run)

	// 审计日志：按保留期限每日清理（0 表示永久保留）
	auditUC := admin.NewAuditUsecase(auditRepo)
	runWorker(worker.NewAuditPurgeJob(auditUC.PurgeExpired, rt.AuditRetentionDays).Run)

	callLogRepo := repository.NewCallLogRepository(pool)
	callLogWorker := worker.NewCallLogWorker(callLogRepo, partitions, cfg.LogQueueSize)
	runWorker(callLogWorker.Run)
	callLogUC := admin.NewCallLogUsecase(callLogRepo)
	usageUC := admin.NewUsageUsecase(repository.NewUsageRepository(pool))

	settingsUC := admin.NewSettingsUsecase(cfg.Settings).WithAudit(auditRepo)
	settingsUC.SetApplier(rt.Apply)
	settingsUC.SetDBPinger(db.Ping)

	gatewaySvc := gateway.NewService(
		gateway.NewAuthenticator(apiKeyCache, lastUsed), sceneCache, sceneRepo,
		provider.NewFactory(), callLogWorker)

	// 实时指标：调用指标（网关埋点）、HTTP 层指标（gin 中间件）、主机/运行时/连接池采样与瓶颈诊断
	callMetrics := metrics.NewCollector()
	httpMetrics := metrics.NewHTTPCollector()
	gatewaySvc.SetMetrics(callMetrics)
	sampler := metrics.NewSampler(metrics.SamplerConfig{
		Source: metrics.NewGopsutilSource(), HTTP: httpMetrics, Calls: callMetrics, Thresholds: rt.Thresholds,
		Pool: func() domain.DBPoolSnapshot { return db.PoolSnapshot(pool) },
		Queue: func() domain.LogQueueSnapshot {
			written, dropped, failed := callLogWorker.Stats()
			return domain.LogQueueSnapshot{Len: callLogWorker.QueueLen(), Cap: callLogWorker.QueueCap(), Written: written, Dropped: dropped, Failed: failed}
		},
	})
	runWorker(sampler.Run)
	realtimeUC := admin.NewRealtimeUsecase(callMetrics, sampler, providerRepo, modelRepo, usageUC, rt.Thresholds)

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

	// 邮件配置经设置存储读取：安装向导刚保存的值无需重启即可用于本次启动的应用
	lookup := cfg.Settings.Lookup
	mail := mailer.New(mailer.Config{Endpoint: lookup("EMAIL_ENDPOINT"), APIKey: lookup("EMAIL_API_KEY"), FromAddress: lookup("EMAIL_FROM_ADDRESS"), FromName: lookup("EMAIL_FROM_NAME")})
	registerUC := admin.NewRegisterUsecase(adminUserRepo, repository.NewEmailCodeRepository(pool), mail,
		workspaceRepo, repository.NewMembershipRepository(pool), repository.NewInvitationRepository(pool), session.NewSigner(sessionSecret))

	mcpTokenUC := admin.NewMcpTokenUsecase(repository.NewMcpTokenRepository(pool), adminUserRepo, workspaceRepo, membershipUC)
	mcpTokenUC.SetSealKey(sessionSecret)
	teamUC := admin.NewTeamUsecase(repository.NewInvitationRepository(pool), adminUserRepo, workspaceRepo, mail)

	mcpServer := mcp.NewServer(mcp.BuildTools(mcp.Deps{
		Scene: sceneUC, Provider: providerUC, ApiKey: apiKeyUC, CallLog: callLogUC,
		Workspace: workspaceUC, Membership: membershipUC, Team: teamUC,
	}))

	handler := apihttp.NewRouter(apihttp.Deps{
		Env:                cfg.Env,
		SwaggerEnabled:     cfg.SwaggerEnabled,
		CORSAllowedOrigins: cfg.CORSAllowedOrigins,
		Workspace:          workspaceUC,
		Auth:               authUC,
		User:               userUC,
		Register:           registerUC,
		Team:               teamUC,
		Membership:         membershipUC,
		Provider:           providerUC,
		Scene:              sceneUC,
		ApiKey:             apiKeyUC,
		McpToken:           mcpTokenUC,
		McpServer:          mcpServer,
		Playground:         playgroundUC,
		CallLog:            callLogUC,
		Usage:              usageUC,
		Settings:           settingsUC,
		Audit:              auditUC,
		SQLConsole:         admin.NewSQLConsoleUsecase(repository.NewSQLConsoleRepository(sqlPool, 30*time.Second)).WithAudit(auditRepo),
		EvalDataset:        evalDatasetUC,
		EvalTask:           evalTaskUC,
		EvalReport:         evalReportUC,
		Gateway:            gatewaySvc,
		MaxBodyBytes:       rt.MaxBodyBytes,
		GlobalDebug:        rt.GlobalDebug,
		WebDistDir:         cfg.WebDistDir,
		SessionSecret:      sessionSecret,
		SessionTTL:         rt.SessionTTL,
		Realtime:           realtimeUC,
		HTTPMetrics:        httpMetrics,
		CookieSecure:       cfg.CookieSecure,
	})

	return &App{Handler: handler, stop: func() { stopAll(); sqlPool.Close(); pool.Close() }}, nil
}

// sqlConsoleMaxConns SQL 控制台独立连接池的最大连接数（并发执行数上限）。
const sqlConsoleMaxConns = 3

// newSQLConsolePool 复用业务库连接参数，创建仅供 SQL 控制台使用的隔离连接池（按需建连，空闲即释放）。
func newSQLConsolePool(ctx context.Context, base *pgxpool.Pool) (*pgxpool.Pool, error) {
	cfg := base.Config().Copy()
	cfg.MaxConns, cfg.MinConns = sqlConsoleMaxConns, 0
	cfg.MaxConnIdleTime = time.Minute
	return pgxpool.NewWithConfig(ctx, cfg)
}
