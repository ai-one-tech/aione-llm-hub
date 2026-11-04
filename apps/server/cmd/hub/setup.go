package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	apihttp "aione-llm-hub/server/internal/adapter/http"
	"aione-llm-hub/server/internal/adapter/repository"
	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/config"
	"aione-llm-hub/server/internal/infra/db"
	"aione-llm-hub/server/internal/infra/runtimecfg"
	"aione-llm-hub/server/internal/usecase/port"
	"aione-llm-hub/server/internal/usecase/setup"

	"github.com/jackc/pgx/v5/pgxpool"
)

// setupBackend 实现 setup.Backend：把安装用例需要的外部能力接到真实基础设施上。
type setupBackend struct {
	cfg   *config.Config
	rt    *runtimecfg.Runtime
	sw    *apihttp.Switchable
	onApp func(*App)
}

func (b *setupBackend) Probe(ctx context.Context, dsn string) port.DBProbeResult {
	return db.Probe(ctx, dsn)
}

// ConfigWritable 配置目录可写，且向导要保存的键没有被进程环境变量占用（否则保存会失败、重启后又回到安装模式）。
func (b *setupBackend) ConfigWritable() error {
	for _, k := range []string{"DATABASE_URL", "SETUP_COMPLETED"} {
		if b.cfg.Settings.LockedByEnv(k) {
			return fmt.Errorf("%s 由环境变量控制，向导无法保存，请移除该环境变量", k)
		}
	}
	return b.cfg.Settings.CheckWritable()
}

func (b *setupBackend) CurrentSessionSecret() string { return b.cfg.Settings.Lookup("SESSION_SECRET") }

func (b *setupBackend) CurrentEmail() setup.EmailInput {
	l := b.cfg.Settings.Lookup
	return setup.EmailInput{Endpoint: l("EMAIL_ENDPOINT"), APIKey: l("EMAIL_API_KEY"), FromAddress: l("EMAIL_FROM_ADDRESS"), FromName: l("EMAIL_FROM_NAME")}
}

func (b *setupBackend) Migrate(dsn string, progress func(applied, total int)) error {
	return db.MigrateUpWithProgress(dsn, b.cfg.MigrationsDir, progress)
}

func (b *setupBackend) Connect(ctx context.Context, dsn string) (setup.Session, error) {
	pool, err := db.NewPool(ctx, dsn, b.cfg.DBMaxConns)
	if err != nil {
		return nil, err
	}
	return &setupSession{b: b, pool: pool}, nil
}

// Persist 把连接串、会话密钥与「已完成初始化」标记写入设置文件，并标记为进程已采用（系统设置页不再提示待重启）。
// 会话密钥总是落盘到设置文件，不依赖 .env；仅当它由环境变量控制时无法写入，此时只允许与环境变量值一致。
func (b *setupBackend) Persist(dsn, sessionSecret string, email map[string]string) error {
	changes := map[string]string{"DATABASE_URL": dsn, "SETUP_COMPLETED": "true"}
	if b.cfg.Settings.LockedByEnv("SESSION_SECRET") {
		if sessionSecret != b.cfg.Settings.Lookup("SESSION_SECRET") {
			return fmt.Errorf("SESSION_SECRET 由环境变量控制，无法修改")
		}
	} else {
		changes["SESSION_SECRET"] = sessionSecret
	}
	// 邮件配置可选；被环境变量控制的项以环境变量为准，不写入
	applied := []string{"DATABASE_URL", "SESSION_SECRET", "SETUP_COMPLETED"}
	for k, v := range email {
		if !b.cfg.Settings.LockedByEnv(k) {
			changes[k] = v
			applied = append(applied, k)
		}
	}
	if err := b.cfg.Settings.Save(changes); err != nil {
		return err
	}
	b.cfg.Settings.MarkApplied(applied...)
	return nil
}

// setupSession 一次初始化持有的连接池。Activate 成功后所有权转移给 App，Close 变为空操作。
type setupSession struct {
	b    *setupBackend
	pool *pgxpool.Pool
	mu   sync.Mutex
	done bool // 连接池所有权已转移
}

// resetSQL 清空当前账号在当前 schema 下拥有的对象。
// 不使用 DROP OWNED BY：它会连带撤销该账号被授予的权限，可能让之后的迁移因权限不足而失败；
// 这里只处理当前 schema、且属于当前账号的表（含分区表）、视图、函数、序列与枚举类型，扩展自带的对象不受影响。
const resetSQL = `
DO $$
DECLARE r record;
BEGIN
  FOR r IN SELECT c.relname AS n, c.relkind AS k FROM pg_class c
           JOIN pg_namespace ns ON ns.oid = c.relnamespace
           WHERE ns.nspname = current_schema() AND pg_get_userbyid(c.relowner) = current_user
             AND c.relkind IN ('r','p','v','m','f') AND NOT c.relispartition
             AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.objid = c.oid AND d.deptype = 'e')
  LOOP
    IF r.k IN ('v') THEN EXECUTE format('DROP VIEW IF EXISTS %I.%I CASCADE', current_schema(), r.n);
    ELSIF r.k = 'm' THEN EXECUTE format('DROP MATERIALIZED VIEW IF EXISTS %I.%I CASCADE', current_schema(), r.n);
    ELSIF r.k = 'f' THEN EXECUTE format('DROP FOREIGN TABLE IF EXISTS %I.%I CASCADE', current_schema(), r.n);
    ELSE EXECUTE format('DROP TABLE IF EXISTS %I.%I CASCADE', current_schema(), r.n);
    END IF;
  END LOOP;
  FOR r IN SELECT p.oid::regprocedure::text AS f, p.prokind AS k FROM pg_proc p
           JOIN pg_namespace ns ON ns.oid = p.pronamespace
           WHERE ns.nspname = current_schema() AND pg_get_userbyid(p.proowner) = current_user
             AND p.prokind IN ('f','p')
             AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.objid = p.oid AND d.deptype = 'e')
  LOOP
    IF r.k = 'p' THEN EXECUTE 'DROP PROCEDURE IF EXISTS ' || r.f || ' CASCADE';
    ELSE EXECUTE 'DROP FUNCTION IF EXISTS ' || r.f || ' CASCADE';
    END IF;
  END LOOP;
  FOR r IN SELECT c.relname AS n FROM pg_class c JOIN pg_namespace ns ON ns.oid = c.relnamespace
           WHERE ns.nspname = current_schema() AND pg_get_userbyid(c.relowner) = current_user AND c.relkind = 'S'
  LOOP
    EXECUTE format('DROP SEQUENCE IF EXISTS %I.%I CASCADE', current_schema(), r.n);
  END LOOP;
  FOR r IN SELECT t.typname AS n FROM pg_type t JOIN pg_namespace ns ON ns.oid = t.typnamespace
           WHERE ns.nspname = current_schema() AND pg_get_userbyid(t.typowner) = current_user AND t.typtype = 'e'
  LOOP
    EXECUTE format('DROP TYPE IF EXISTS %I.%I CASCADE', current_schema(), r.n);
  END LOOP;
END $$`

func (s *setupSession) Reset(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, resetSQL)
	return err
}

func (s *setupSession) SeedAdmin(ctx context.Context, username, passwordHash string) error {
	repo := repository.NewAdminUserRepository(s.pool)
	n, err := repo.Count(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		return setup.ErrInitialized
	}
	if _, err := repo.Create(ctx, username, "超级管理员", passwordHash, "setup", true); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return setup.ErrInitialized
		}
		return err
	}
	return nil
}

func (s *setupSession) Activate(ctx context.Context, sessionSecret string) error {
	app, err := buildApp(ctx, s.b.cfg, s.b.rt, s.pool, sessionSecret)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.done = true
	s.mu.Unlock()
	s.b.onApp(app)
	s.b.sw.Set(app.Handler) // 原子切换：此后安装接口不复存在
	return nil
}

func (s *setupSession) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.done {
		s.pool.Close()
	}
}

// newSetupHandler 构建安装模式路由。onApp 在切换为正常模式时接收新的 App，供退出时停止。
func newSetupHandler(cfg *config.Config, rt *runtimecfg.Runtime, sw *apihttp.Switchable, onApp func(*App)) http.Handler {
	be := &setupBackend{cfg: cfg, rt: rt, sw: sw, onApp: onApp}
	uc := setup.New(be, cfg.SetupLocalDatabaseURL, cfg.SetupToken != "")
	uc.SetPrefill(cfg.DatabaseURL) // 已配置的连接串仅用于页面回填
	return apihttp.NewSetupRouter(apihttp.SetupDeps{
		Env: cfg.Env, Setup: uc, Token: cfg.SetupToken, WebDistDir: cfg.WebDistDir,
	})
}
