package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/usecase/port"
)

const (
	groupService  = "服务"
	groupDatabase = "数据库"
	groupLog      = "日志"
	groupSecurity = "会话与安全"
	groupEval     = "评测"
	groupEmail    = "邮件"
	groupMetrics  = "监控诊断"
)

// spec 参数注册表项：校验规则与默认值只在此定义一次。
type spec struct {
	port.SettingDef
	Default  func(env string) string
	Validate func(string) error
	// Hidden 不出现在系统设置页（页面无法查看或修改），但可被服务内部读写并持久化到覆盖文件。
	Hidden bool
}

func constDefault(v string) func(string) string { return func(string) string { return v } }

var specs = []spec{
	// 是否已完成首次安装：显式 false 强制进入安装模式，显式 true 走正常模式，未设置则按是否配置了数据库推断。
	{SettingDef: port.SettingDef{Key: "SETUP_COMPLETED", Group: groupService, Label: "是否已完成初始化", Kind: "bool", Mode: port.SettingRestart},
		Default: constDefault(""), Validate: validBool, Hidden: true},
	{SettingDef: port.SettingDef{Key: "HTTP_ADDR", Group: groupService, Label: "HTTP 监听地址", Kind: "string", Mode: port.SettingRestart},
		Default: constDefault(":40001"), Validate: validAddr},
	{SettingDef: port.SettingDef{Key: "SWAGGER_ENABLED", Group: groupService, Label: "启用 Swagger 文档", Kind: "bool", Mode: port.SettingRestart},
		Default: func(env string) string { return strconv.FormatBool(env != EnvProd && env != EnvLocalProd) }, Validate: validBool},
	{SettingDef: port.SettingDef{Key: "DATABASE_URL", Group: groupDatabase, Label: "数据库连接串", Kind: "secret", Mode: port.SettingRestart, Sensitive: true},
		Default: constDefault(""), Validate: validDatabaseURL},
	{SettingDef: port.SettingDef{Key: "DB_MAX_CONNS", Group: groupDatabase, Label: "数据库最大连接数", Kind: "int", Mode: port.SettingRestart},
		Default: constDefault("10"), Validate: validPositiveInt},
	{SettingDef: port.SettingDef{Key: "LOG_LEVEL", Group: groupLog, Label: "日志级别", Kind: "enum", Mode: port.SettingHot,
		Options: []string{"debug", "info", "warn", "error"}},
		Default: constDefault("info"), Validate: validLogLevel},
	{SettingDef: port.SettingDef{Key: "GLOBAL_DEBUG", Group: groupLog, Label: "全局记录 debug 日志（开启：所有调用记录原始请求/响应，不改变响应内容；响应附带 debug 仍以请求的 debug 参数为准）", Kind: "bool", Mode: port.SettingHot},
		Default: constDefault("false"), Validate: validBool},
	{SettingDef: port.SettingDef{Key: "LOG_RETENTION_DAYS", Group: groupLog, Label: "调用日志保留天数（下一轮分区维护起生效）", Kind: "int", Mode: port.SettingHot},
		Default: constDefault("30"), Validate: validPositiveInt},
	{SettingDef: port.SettingDef{Key: "AUDIT_RETENTION_DAYS", Group: groupLog, Label: "审计日志保留天数（0 表示永久保留）", Kind: "int", Mode: port.SettingHot},
		Default: constDefault("365"), Validate: validNonNegativeInt},
	{SettingDef: port.SettingDef{Key: "LOG_QUEUE_SIZE", Group: groupLog, Label: "调用日志队列长度", Kind: "int", Mode: port.SettingRestart},
		Default: constDefault("10000"), Validate: validPositiveInt},
	{SettingDef: port.SettingDef{Key: "SESSION_SECRET", Group: groupSecurity, Label: "会话签名密钥（重启后所有现有会话失效）", Kind: "secret", Mode: port.SettingRestart, Sensitive: true},
		Default: constDefault(""), Validate: validSessionSecret},
	{SettingDef: port.SettingDef{Key: "SESSION_TTL_HOURS", Group: groupSecurity, Label: "会话有效期（小时，仅影响新会话）", Kind: "int", Mode: port.SettingHot},
		Default: constDefault("12"), Validate: validPositiveInt},
	{SettingDef: port.SettingDef{Key: "MAX_REQUEST_BODY_BYTES", Group: groupSecurity, Label: "网关请求体上限（字节）", Kind: "int", Mode: port.SettingHot},
		Default: constDefault("1048576"), Validate: validPositiveInt},

	{SettingDef: port.SettingDef{Key: "EMAIL_ENDPOINT", Group: groupEmail, Label: "邮件服务地址（Resend 兼容，例如 https://api.resend.com；留空则验证码仅写入服务日志）", Kind: "string", Mode: port.SettingRestart},
		Default: constDefault(""), Validate: validOptionalURL},
	{SettingDef: port.SettingDef{Key: "EMAIL_API_KEY", Group: groupEmail, Label: "邮件服务 API Key", Kind: "secret", Mode: port.SettingRestart, Sensitive: true},
		Default: constDefault(""), Validate: func(string) error { return nil }},
	{SettingDef: port.SettingDef{Key: "EMAIL_FROM_ADDRESS", Group: groupEmail, Label: "发件人邮箱", Kind: "string", Mode: port.SettingRestart},
		Default: constDefault(""), Validate: func(string) error { return nil }},
	{SettingDef: port.SettingDef{Key: "EMAIL_FROM_NAME", Group: groupEmail, Label: "发件人名称", Kind: "string", Mode: port.SettingRestart},
		Default: constDefault("AiOne LLM Hub"), Validate: func(string) error { return nil }},

	{SettingDef: port.SettingDef{Key: "METRICS_ALERT_CPU_PCT", Group: groupMetrics, Label: "CPU 使用率告警阈值（%，连续 3 次采样越线才提示）", Kind: "int", Mode: port.SettingHot},
		Default: constDefault("85"), Validate: validPercent},
	{SettingDef: port.SettingDef{Key: "METRICS_ALERT_MEM_PCT", Group: groupMetrics, Label: "内存使用率告警阈值（%）", Kind: "int", Mode: port.SettingHot},
		Default: constDefault("85"), Validate: validPercent},
	{SettingDef: port.SettingDef{Key: "METRICS_ALERT_DB_POOL_PCT", Group: groupMetrics, Label: "数据库连接池使用率告警阈值（%；有请求等待连接时也会提示）", Kind: "int", Mode: port.SettingHot},
		Default: constDefault("90"), Validate: validPercent},
	{SettingDef: port.SettingDef{Key: "METRICS_ALERT_LOG_QUEUE_PCT", Group: groupMetrics, Label: "调用日志队列使用率告警阈值（%；有日志被丢弃时也会提示）", Kind: "int", Mode: port.SettingHot},
		Default: constDefault("80"), Validate: validPercent},
	{SettingDef: port.SettingDef{Key: "METRICS_ALERT_GC_PAUSE_MS", Group: groupMetrics, Label: "GC 最大暂停告警阈值（毫秒）", Kind: "int", Mode: port.SettingHot},
		Default: constDefault("50"), Validate: validPositiveInt},
	{SettingDef: port.SettingDef{Key: "METRICS_ALERT_GOROUTINE_GROWTH_PCT", Group: groupMetrics, Label: "goroutine 数增长告警阈值（%，约 5 分钟内的增长）", Kind: "int", Mode: port.SettingHot},
		Default: constDefault("50"), Validate: validPositiveInt},
	{SettingDef: port.SettingDef{Key: "METRICS_ALERT_HTTP_5XX_PCT", Group: groupMetrics, Label: "HTTP 5xx 占比告警阈值（%，近 5 分钟，请求数不少于 20 才判定）", Kind: "int", Mode: port.SettingHot},
		Default: constDefault("5"), Validate: validPercent},
	{SettingDef: port.SettingDef{Key: "METRICS_ABNORMAL_MIN_CALLS", Group: groupMetrics, Label: "供应商/模型判定为异常所需的最少调用数（近 5 分钟）", Kind: "int", Mode: port.SettingHot},
		Default: constDefault("10"), Validate: validPositiveInt},
	{SettingDef: port.SettingDef{Key: "METRICS_ABNORMAL_ERR_PCT", Group: groupMetrics, Label: "供应商/模型判定为异常的错误率阈值（%，近 5 分钟）", Kind: "int", Mode: port.SettingHot},
		Default: constDefault("20"), Validate: validPercent},

	{SettingDef: port.SettingDef{Key: "EVAL_MAX_ITEMS", Group: groupEval, Label: "评测集/单任务最大条目数", Kind: "int", Mode: port.SettingRestart},
		Default: constDefault("500"), Validate: validPositiveInt},
	{SettingDef: port.SettingDef{Key: "EVAL_MAX_CONCURRENCY", Group: groupEval, Label: "评测回放最大并发", Kind: "int", Mode: port.SettingRestart},
		Default: constDefault("8"), Validate: validPositiveInt},
	{SettingDef: port.SettingDef{Key: "EVAL_MAX_CALLS", Group: groupEval, Label: "单个评测任务最大调用量（含评审）", Kind: "int", Mode: port.SettingRestart},
		Default: constDefault("5000"), Validate: validPositiveInt},
	{SettingDef: port.SettingDef{Key: "EVAL_MAX_CANDIDATES", Group: groupEval, Label: "单个评测任务最大候选数", Kind: "int", Mode: port.SettingRestart},
		Default: constDefault("3"), Validate: validPositiveInt},
}

func findSpec(key string) (spec, bool) {
	for _, s := range specs {
		if s.Key == key {
			return s, true
		}
	}
	return spec{}, false
}

func validNonNegativeInt(v string) error {
	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil {
		return errors.New("必须为整数")
	}
	if n < 0 {
		return errors.New("不能为负数")
	}
	return nil
}

func validPositiveInt(v string) error {
	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil {
		return errors.New("必须为整数")
	}
	if n <= 0 {
		return errors.New("必须大于 0")
	}
	return nil
}

func validPercent(v string) error {
	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil {
		return errors.New("必须为整数")
	}
	if n < 1 || n > 100 {
		return errors.New("必须在 1-100 之间")
	}
	return nil
}

func validBool(v string) error {
	if _, err := strconv.ParseBool(v); err != nil {
		return errors.New("必须为 true 或 false")
	}
	return nil
}

func validLogLevel(v string) error {
	switch v {
	case "debug", "info", "warn", "error":
		return nil
	}
	return errors.New("必须为 debug / info / warn / error 之一")
}

func validAddr(v string) error {
	_, port, err := net.SplitHostPort(v)
	if err != nil {
		return errors.New("格式应为 host:port，例如 :40001")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return errors.New("端口必须在 1-65535 之间")
	}
	return nil
}

func validDatabaseURL(v string) error {
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Host == "" {
		return errors.New("必须为 postgres://user:password@host:port/db 格式")
	}
	if _, err := pgxpool.ParseConfig(v); err != nil {
		return fmt.Errorf("连接串无法解析: %w", err)
	}
	return nil
}

func validSessionSecret(v string) error {
	if len(v) < 16 {
		return errors.New("长度不能少于 16 个字符")
	}
	return nil
}

// Store 实现 port.SettingsStore：合并 环境变量 > 覆盖文件 > .env > 默认值，并持久化覆盖文件。
type Store struct {
	mu      sync.RWMutex
	env     string
	path    string
	procEnv map[string]string // 进程启动时已存在的环境变量（锁定）
	file    map[string]string // 覆盖文件内容（仅可编辑键）
	dotenv  map[string]string
	startup map[string]string // 启动时的有效值
}

// overridePath 覆盖文件位置：<ENV_DIR>/settings.<APP_ENV>.json。
func overridePath(dir, env string) string { return filepath.Join(dir, "settings."+env+".json") }

func newStore(env, dir string, dotenv map[string]string) (*Store, error) {
	s := &Store{env: env, path: overridePath(dir, env), procEnv: map[string]string{}, file: map[string]string{}, dotenv: dotenv}
	if s.dotenv == nil {
		s.dotenv = map[string]string{}
	}
	for _, sp := range specs {
		if v, ok := os.LookupEnv(sp.Key); ok {
			s.procEnv[sp.Key] = v
		}
	}
	b, err := os.ReadFile(s.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("读取 %s 失败: %w", s.path, err)
	default:
		raw := map[string]string{}
		if err := json.Unmarshal(b, &raw); err != nil {
			return nil, fmt.Errorf("%s 不是合法 JSON 对象: %w", s.path, err)
		}
		for k, v := range raw {
			if sp, ok := findSpec(k); ok && sp.Mode != port.SettingReadOnly {
				s.file[k] = v
			}
		}
	}
	s.startup = map[string]string{}
	for _, sp := range specs {
		s.startup[sp.Key], _ = s.value(sp)
	}
	return s, nil
}

// Lookup 返回键的原始取值（环境变量 > 覆盖文件 > .env），未设置返回空串。
func (s *Store) Lookup(key string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lookup(key)
}

func (s *Store) lookup(key string) string {
	if v, ok := s.procEnv[key]; ok {
		return v
	}
	// 非「系统设置」登记的键（如 WEB_DIST_DIR、SETUP_TOKEN）不进入覆盖文件，仍须能从进程环境变量读取
	if _, registered := findSpec(key); !registered {
		if v, ok := os.LookupEnv(key); ok {
			return v
		}
	}
	if v, ok := s.file[key]; ok {
		return v
	}
	return s.dotenv[key]
}

func (s *Store) source(key string) string {
	if _, ok := s.procEnv[key]; ok {
		return port.SourceEnv
	}
	if _, ok := s.file[key]; ok {
		return port.SourceFile
	}
	if _, ok := s.dotenv[key]; ok {
		return port.SourceDotenv
	}
	return port.SourceDefault
}

// Effective 返回参数的有效值（未设置时为默认值），供运行期参数初始化使用。
func (s *Store) Effective(key string) string {
	sp, ok := findSpec(key)
	if !ok {
		return ""
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, _ := s.value(sp)
	return v
}

// value 有效值与来源：取值为空时回落到默认值。
func (s *Store) value(sp spec) (string, string) {
	if v := s.lookup(sp.Key); v != "" {
		return v, s.source(sp.Key)
	}
	return sp.Default(s.env), port.SourceDefault
}

func (s *Store) List() []port.SettingValue {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]port.SettingValue, 0, len(specs))
	for _, sp := range specs {
		if sp.Hidden {
			continue
		}
		v, src := s.value(sp)
		_, locked := s.procEnv[sp.Key]
		out = append(out, port.SettingValue{
			SettingDef: sp.SettingDef, Value: v, Default: sp.Default(s.env),
			Running: s.startup[sp.Key], Source: src, Locked: locked,
		})
	}
	return out
}

// LockedByEnv 返回键是否被进程环境变量占用（此时无法由服务保存新值）。
func (s *Store) LockedByEnv(key string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.procEnv[key]
	return ok
}

// CheckWritable 探测设置文件所在目录是否可写（创建并删除临时文件），不改动设置文件本身。
func (s *Store) CheckWritable() error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".writable-*.tmp")
	if err != nil {
		return err
	}
	name := f.Name()
	_ = f.Close()
	return os.Remove(name)
}

// MarkApplied 把指定键当前的有效值记为「进程已采用的值」，使其不再显示为待重启。
// 用于在进程内热应用了新值（如安装向导在线切换数据库）之后。
func (s *Store) MarkApplied(keys ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range keys {
		if sp, ok := findSpec(k); ok {
			s.startup[k], _ = s.value(sp)
		}
	}
}

func (s *Store) Validate(key, value string) error {
	sp, ok := findSpec(key)
	if !ok || sp.Validate == nil {
		return fmt.Errorf("未知参数 %s", key)
	}
	return sp.Validate(value)
}

func (s *Store) Save(changes map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	merged := make(map[string]string, len(s.file)+len(changes))
	for k, v := range s.file {
		merged[k] = v
	}
	for k, v := range changes {
		sp, ok := findSpec(k)
		if !ok || sp.Mode == port.SettingReadOnly {
			return fmt.Errorf("参数 %s 不可修改", k)
		}
		if _, locked := s.procEnv[k]; locked {
			return fmt.Errorf("参数 %s 由环境变量控制", k)
		}
		merged[k] = v
	}
	if err := writeFileAtomic(s.path, merged); err != nil {
		return err
	}
	s.file = merged
	return nil
}

// writeFileAtomic 临时文件 + fsync + rename，权限 0600（含敏感值）。
func writeFileAtomic(path string, m map[string]string) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	cleanup := func(e error) error { _ = f.Close(); _ = os.Remove(tmp); return e }
	if err := f.Chmod(0o600); err != nil {
		return cleanup(err)
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		return cleanup(err)
	}
	if err := f.Sync(); err != nil {
		return cleanup(err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

var _ port.SettingsStore = (*Store)(nil)

func validOptionalURL(v string) error {
	if v == "" {
		return nil
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("必须是 http(s) 地址")
	}
	return nil
}
