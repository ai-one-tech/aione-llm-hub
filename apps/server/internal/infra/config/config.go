// Package config 按 APP_ENV 加载 .env.<APP_ENV>，进程环境变量优先覆盖文件配置。
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

const (
	EnvLocalDev  = "local-dev"
	EnvLocalUAT  = "local-uat"
	EnvLocalProd = "local-prod"
	EnvUAT       = "uat"
	EnvProd      = "prod"
)

// DefaultLocalDatabaseURL 安装向导「本地数据库」的默认连接串：对应 docker-compose.example.yml 里
// 内置 PostgreSQL 服务（服务名 postgres）及其默认的应用账号、库名与密码。部署方改了这些默认值时，
// 需同步设置 SETUP_LOCAL_DATABASE_URL（compose 示例已自动拼好）。
const DefaultLocalDatabaseURL = "postgres://aione:aione_llm_hub@postgres:5432/aione_llm_hub?sslmode=disable"

var validEnvs = []string{EnvLocalDev, EnvLocalUAT, EnvLocalProd, EnvUAT, EnvProd}

type Config struct {
	Env              string
	HTTPAddr         string
	DatabaseURL      string
	DBMaxConns       int32
	LogRetentionDays int
	// AuditRetentionDays 审计日志保留天数，0 表示永久保留
	AuditRetentionDays int
	SessionSecret      string
	LogLevel           string
	SwaggerEnabled     bool
	GlobalDebug        bool // 全局记录 debug 日志：开启后所有调用记录原始请求/响应，不改变响应内容

	SessionTTLHours     int
	LogQueueSize        int
	MaxRequestBodyBytes int64
	MigrationsDir       string
	WebDistDir          string
	// CORSAllowedOrigins 允许浏览器跨域调用 /v1/* 网关接口的来源（精确匹配，已规范化）；为空则不启用 CORS。
	CORSAllowedOrigins []string

	// 评测上限（见 eval-task 规范）
	EvalMaxItems       int
	EvalMaxConcurrency int
	EvalMaxCalls       int
	EvalMaxCandidates  int

	// 邮件服务（注册验证码）；任一必填项为空时不真实发送，仅写日志
	EmailEndpoint    string
	EmailAPIKey      string
	EmailFromAddress string
	EmailFromName    string

	// SetupMode 为真时服务以安装模式启动，由首次安装向导完成配置。
	// 仅由 SETUP_COMPLETED 控制：未设置或为 false 即安装模式，为 true 才是正常模式。
	SetupMode bool
	// SetupLocalDatabaseURL 内置数据库连接串，仅供安装向导的「本地数据库」选项使用，不返回给浏览器；
	// 未配置时默认指向 docker-compose 里的 postgres 服务（见 DefaultLocalDatabaseURL）。
	SetupLocalDatabaseURL string
	// SetupToken 非空时，安装向导的数据库测试与初始化接口必须携带该令牌。
	SetupToken string
	// AutoMigrate 为真时，正常模式启动前自动执行未应用的迁移。
	AutoMigrate bool
	// CookieSecure 会话 Cookie 是否带 Secure 属性；未配置时 prod/uat 为真。
	CookieSecure bool

	// Settings 参数合并视图与覆盖文件持久化，供系统设置页面使用。
	Settings *Store
}

// IsProdLike 生产或连接生产资源的环境。
func (c *Config) IsProdLike() bool { return c.Env == EnvProd || c.Env == EnvLocalProd }

// Load 加载配置。优先级：进程环境变量 > 覆盖文件 settings.<APP_ENV>.json > .env.<APP_ENV> > 默认值。
func Load() (*Config, error) {
	env := os.Getenv("APP_ENV")
	if env == "" {
		return nil, fmt.Errorf("APP_ENV 未设置，必须为 %s 之一", strings.Join(validEnvs, " / "))
	}
	if !contains(validEnvs, env) {
		return nil, fmt.Errorf("APP_ENV=%q 非法，必须为 %s 之一", env, strings.Join(validEnvs, " / "))
	}

	// 读取 .env 但不写入进程环境：由 Store 按优先级合并，从而区分每个参数的来源
	dir := getString(osGet, "ENV_DIR", "env")
	file := filepath.Join(dir, ".env."+env)
	dotenv, err := godotenv.Read(file)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("读取 %s 失败: %w", file, err)
		}
		slog.Warn("配置文件不存在，仅使用进程环境变量", "file", file)
	}
	store, err := newStore(env, dir, dotenv)
	if err != nil {
		return nil, err
	}
	get := store.Lookup

	c := &Config{
		Env:                env,
		HTTPAddr:           getString(get, "HTTP_ADDR", ":40001"),
		DatabaseURL:        get("DATABASE_URL"),
		LogRetentionDays:   30,
		AuditRetentionDays: 365,
		SessionSecret:      get("SESSION_SECRET"),
		LogLevel:           getString(get, "LOG_LEVEL", "info"),
		EmailEndpoint:      get("EMAIL_ENDPOINT"),
		EmailAPIKey:        get("EMAIL_API_KEY"),
		EmailFromAddress:   get("EMAIL_FROM_ADDRESS"),
		EmailFromName:      getString(get, "EMAIL_FROM_NAME", "AiOne LLM Hub"),
		Settings:           store,
	}

	var errs []error
	if c.DBMaxConns, err = getInt32(get, "DB_MAX_CONNS", 10); err != nil {
		errs = append(errs, err)
	}
	if days, err := getInt32(get, "LOG_RETENTION_DAYS", 30); err != nil {
		errs = append(errs, err)
	} else {
		c.LogRetentionDays = int(days)
	}
	if days, err := getInt32(get, "AUDIT_RETENTION_DAYS", 365); err != nil {
		errs = append(errs, err)
	} else {
		c.AuditRetentionDays = int(days)
	}
	if v, err := getInt32(get, "SESSION_TTL_HOURS", 12); err != nil {
		errs = append(errs, err)
	} else {
		c.SessionTTLHours = int(v)
	}
	if v, err := getInt32(get, "LOG_QUEUE_SIZE", 10000); err != nil {
		errs = append(errs, err)
	} else {
		c.LogQueueSize = int(v)
	}
	if v, err := getInt32(get, "MAX_REQUEST_BODY_BYTES", 64<<20); err != nil {
		errs = append(errs, err)
	} else {
		c.MaxRequestBodyBytes = int64(v)
	}
	for _, e := range []struct {
		key string
		def int32
		dst *int
	}{
		{"EVAL_MAX_ITEMS", 500, &c.EvalMaxItems},
		{"EVAL_MAX_CONCURRENCY", 8, &c.EvalMaxConcurrency},
		{"EVAL_MAX_CALLS", 5000, &c.EvalMaxCalls},
		{"EVAL_MAX_CANDIDATES", 3, &c.EvalMaxCandidates},
	} {
		v, err := getInt32(get, e.key, e.def)
		switch {
		case err != nil:
			errs = append(errs, err)
		case v <= 0:
			errs = append(errs, fmt.Errorf("%s 必须大于 0", e.key))
		default:
			*e.dst = int(v)
		}
	}
	// 模式只由 SETUP_COMPLETED 决定，未设置视为 false（安装模式）；已配置的 DATABASE_URL 仅用于向导页面回填
	c.SetupMode = true
	if v := get("SETUP_COMPLETED"); v != "" {
		completed, perr := strconv.ParseBool(v)
		switch {
		case perr != nil:
			errs = append(errs, fmt.Errorf("SETUP_COMPLETED 不是合法布尔值: %w", perr))
		case completed && c.DatabaseURL == "":
			errs = append(errs, errors.New("SETUP_COMPLETED=true 但未配置 DATABASE_URL"))
		default:
			c.SetupMode = !completed
		}
	}
	c.SetupLocalDatabaseURL = getString(get, "SETUP_LOCAL_DATABASE_URL", DefaultLocalDatabaseURL)
	c.SetupToken = get("SETUP_TOKEN")
	if c.AutoMigrate, err = getBool(get, "AUTO_MIGRATE", false); err != nil {
		errs = append(errs, err)
	}
	if c.CookieSecure, err = getBool(get, "COOKIE_SECURE", env == EnvProd || env == EnvUAT); err != nil {
		errs = append(errs, err)
	}
	c.MigrationsDir = getString(get, "MIGRATIONS_DIR", "migrations")
	c.WebDistDir = get("WEB_DIST_DIR") // 可选：由本服务托管前端静态资源
	if c.CORSAllowedOrigins, err = parseOrigins(get("CORS_ALLOWED_ORIGINS")); err != nil {
		errs = append(errs, err)
	}
	if c.GlobalDebug, err = getBool(get, "GLOBAL_DEBUG", false); err != nil {
		errs = append(errs, err)
	}
	// Swagger 默认：生产类环境关闭，其余开启，可由环境变量显式覆盖
	if c.SwaggerEnabled, err = getBool(get, "SWAGGER_ENABLED", !c.IsProdLike()); err != nil {
		errs = append(errs, err)
	}

	// 安装模式（无数据库连接串）不要求会话密钥，由安装向导在初始化时生成并持久化
	if !c.SetupMode && c.SessionSecret == "" {
		errs = append(errs, errors.New("SESSION_SECRET 必填"))
	}
	if c.AuditRetentionDays < 0 {
		errs = append(errs, errors.New("AUDIT_RETENTION_DAYS 不能为负数（0 表示永久保留）"))
	}
	if c.LogRetentionDays <= 0 {
		errs = append(errs, errors.New("LOG_RETENTION_DAYS 必须大于 0"))
	}
	if c.SessionTTLHours <= 0 {
		errs = append(errs, errors.New("SESSION_TTL_HOURS 必须大于 0"))
	}
	if c.LogQueueSize <= 0 {
		errs = append(errs, errors.New("LOG_QUEUE_SIZE 必须大于 0"))
	}
	if c.MaxRequestBodyBytes <= 0 {
		errs = append(errs, errors.New("MAX_REQUEST_BODY_BYTES 必须大于 0"))
	}
	if env == EnvLocalProd && get("CONFIRM_PROD") != "true" {
		errs = append(errs, errors.New("local-prod 连接生产资源，需显式设置 CONFIRM_PROD=true"))
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return c, nil
}

// LogValue 脱敏输出：密码、密钥、连接串只显示是否已设置。
func (c *Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("env", c.Env),
		slog.String("http_addr", c.HTTPAddr),
		slog.Bool("setup_mode", c.SetupMode),
		slog.Bool("database_url_set", c.DatabaseURL != ""),
		slog.Bool("setup_local_database_set", c.SetupLocalDatabaseURL != ""),
		slog.Bool("setup_token_set", c.SetupToken != ""),
		slog.Bool("auto_migrate", c.AutoMigrate),
		slog.Bool("cookie_secure", c.CookieSecure),
		slog.Int("db_max_conns", int(c.DBMaxConns)),
		slog.Int("log_retention_days", c.LogRetentionDays),
		slog.Bool("session_secret_set", c.SessionSecret != ""),
		slog.String("log_level", c.LogLevel),
		slog.Bool("swagger_enabled", c.SwaggerEnabled),
		slog.Int("session_ttl_hours", c.SessionTTLHours),
		slog.Int("log_queue_size", c.LogQueueSize),
		slog.Int64("max_request_body_bytes", c.MaxRequestBodyBytes),
	)
}

// parseOrigins 解析逗号分隔的来源列表。每项必须是 scheme://host[:port]（http/https，无路径、无凭据），
// 统一为小写并去掉末尾斜杠。出现 "*" 表示允许任意来源，此时结果恰为 ["*"]：
// 网关用 API Key 鉴权且不下发 Allow-Credentials，放开来源不会暴露 Cookie 登录态。
func parseOrigins(raw string) ([]string, error) {
	var out []string
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if item == "*" {
			return []string{"*"}, nil
		}
		u, err := url.Parse(item)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
			u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
			return nil, fmt.Errorf("CORS_ALLOWED_ORIGINS 含非法来源 %q，须形如 https://example.com[:端口]", item)
		}
		out = append(out, strings.ToLower(u.Scheme+"://"+u.Host))
	}
	return out, nil
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

type getter func(key string) string

func osGet(key string) string { return os.Getenv(key) }

func getString(get getter, key, def string) string {
	if v := get(key); v != "" {
		return v
	}
	return def
}

func getInt32(get getter, key string, def int32) (int32, error) {
	v := get(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%s 不是合法整数: %w", key, err)
	}
	return int32(n), nil
}

func getBool(get getter, key string, def bool) (bool, error) {
	v := get(key)
	if v == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s 不是合法布尔值: %w", key, err)
	}
	return b, nil
}
