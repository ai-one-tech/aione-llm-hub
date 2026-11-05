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

	apihttp "aione-llm-hub/server/internal/adapter/http"
	"aione-llm-hub/server/internal/infra/config"
	"aione-llm-hub/server/internal/infra/logger"
	"aione-llm-hub/server/internal/infra/runtimecfg"
	"aione-llm-hub/server/internal/pkg/buildinfo"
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
	slog.Info("运行环境", "APP_ENV", cfg.Env)
	slog.Info("版本信息", "version", buildinfo.Version, "commit", buildinfo.Commit, "buildTime", buildinfo.BuildTime)
	slog.Info("配置已加载", "config", cfg)
	if cfg.IsProdLike() {
		slog.Warn("当前运行在生产类环境", "env", cfg.Env)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	sw := apihttp.NewSwitchable()
	var holder appHolder
	defer holder.Stop()

	if cfg.SetupMode {
		slog.Warn("未配置数据库，进入安装模式，请在浏览器打开首页完成初始化")
		if cfg.SetupToken == "" {
			slog.Warn("安装窗口已开放且未设置 SETUP_TOKEN：任何能访问本服务的人都可以完成安装，公网部署请先设置令牌或限制访问来源")
		}
		sw.Set(newSetupHandler(cfg, rt, sw, holder.Set))
	} else {
		app, err := startNormal(ctx, cfg, rt)
		if err != nil {
			return err
		}
		holder.Set(app)
		sw.Set(app.Handler)
	}

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: sw, ReadHeaderTimeout: 10 * time.Second}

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

// appHolder 持有当前运行的 App：安装向导在后台 goroutine 里切换时写入，退出时读取。
type appHolder struct {
	mu  sync.Mutex
	app *App
}

func (h *appHolder) Set(a *App) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.app = a
}

func (h *appHolder) Stop() {
	h.mu.Lock()
	a := h.app
	h.mu.Unlock()
	if a != nil {
		a.Stop()
	}
}
