// Package setup 首次安装向导用例：数据库检测、异步初始化与状态机。
package setup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/mask"
	"aione-llm-hub/server/internal/pkg/secret"
	"aione-llm-hub/server/internal/usecase/admin"
	"aione-llm-hub/server/internal/usecase/port"
)

// 数据库类型。
const (
	DBLocal  = "local"
	DBRemote = "remote"
)

// 检测项状态。
const (
	CheckPass = "pass"
	CheckFail = "fail"
	CheckWarn = "warn"
)

// 初始化状态与阶段。
const (
	StateIdle    = "idle"
	StateRunning = "running"
	StateDone    = "done"
	StateFailed  = "failed"

	PhaseValidating = "validating"
	PhaseConnecting = "connecting"
	PhaseResetting  = "resetting"
	PhaseMigrating  = "migrating"
	PhaseSeeding    = "seeding"
	PhasePersisting = "persisting"
	PhaseActivating = "activating"
)

// 目标库已初始化时用户的选择。
const (
	ActionReset = "reset" // 清空当前账号拥有的全部对象与数据后重新初始化
	ActionSkip  = "skip"  // 保留现有数据与管理员，跳过创建管理员（仍应用未执行的迁移）
)

// minServerVersionNum 最低 PostgreSQL 版本 13。
const minServerVersionNum = 130000

// EmailInput 邮件服务配置（Resend 兼容）。
type EmailInput struct {
	Endpoint    string
	APIKey      string
	FromAddress string
	FromName    string
}

// Values 转为设置键值；仅包含非空项，空值表示沿用已有配置。
func (e EmailInput) Values() map[string]string {
	out := map[string]string{}
	for k, v := range map[string]string{
		"EMAIL_ENDPOINT": e.Endpoint, "EMAIL_API_KEY": e.APIKey,
		"EMAIL_FROM_ADDRESS": e.FromAddress, "EMAIL_FROM_NAME": e.FromName,
	} {
		if v = strings.TrimSpace(v); v != "" {
			out[k] = v
		}
	}
	return out
}

// Input 向导提交的全部输入。
type Input struct {
	AdminUsername string
	AdminPassword string
	DBType        string
	Host          string
	Port          int
	User          string
	Password      string
	Database      string
	SSLMode       string
	// SessionSecret 会话签名密钥：留空沿用已有值或自动生成。
	SessionSecret string
	// Email 邮件服务（注册验证码）：可选，全部留空则不写入、沿用已有配置。
	Email EmailInput
	// ExistingDataAction 目标库已初始化时的选择：reset 清空重新初始化，skip 跳过数据库初始化；未初始化时留空。
	ExistingDataAction string
	// ResetConfirm 选择 reset 时必须原样输入的数据库名，作为不可恢复操作的二次确认。
	ResetConfirm string
}

// Check 单个检测项结果。
type Check struct {
	Name    string
	Status  string
	Message string
}

// TestResult 检测汇总，OK 表示不存在失败项。
type TestResult struct {
	OK     bool
	Checks []Check
	// ExistingData 目标库已初始化（已有管理员，或迁移处于 dirty），需要用户选择清空重来或跳过。
	ExistingData bool
	// MigrationDirty 迁移处于 dirty 状态：此时不允许跳过，只能清空重新初始化。
	MigrationDirty bool
	// DatabaseName 目标库名，仅在 ExistingData 时给出，供页面作二次确认。
	DatabaseName string
}

// Prefill 已配置的数据库连接信息，用于向导页面回填（含明文密码）。
type Prefill struct {
	Host     string
	Port     int
	User     string
	Password string
	Database string
	SSLMode  string
}

// Status 安装状态，不含任何敏感信息。
type Status struct {
	Initialized            bool
	State                  string
	Phase                  string
	Message                string
	MigrationApplied       int
	MigrationTotal         int
	LocalDatabaseAvailable bool
	TokenRequired          bool
	Prefill                *Prefill   // 已配置 DATABASE_URL 时的回填信息
	SessionSecret          string     // 已存在的会话密钥（回填用）
	Email                  EmailInput // 已配置的邮件服务（回填用）
}

// Session 一次初始化中持有的数据库会话。Activate 成功后连接池所有权转移给应用，之后 Close 为空操作。
type Session interface {
	// Reset 清空当前账号在当前模式下拥有的表、视图、函数、序列与枚举类型（不可恢复）。
	Reset(ctx context.Context) error
	SeedAdmin(ctx context.Context, username, passwordHash string) error
	Activate(ctx context.Context, sessionSecret string) error
	Close()
}

// Backend 安装所需的外部能力，由组合根注入。
type Backend interface {
	Probe(ctx context.Context, dsn string) port.DBProbeResult
	ConfigWritable() error
	CurrentSessionSecret() string
	CurrentEmail() EmailInput
	Migrate(dsn string, progress func(applied, total int)) error
	Connect(ctx context.Context, dsn string) (Session, error)
	Persist(dsn, sessionSecret string, email map[string]string) error
}

// Usecase 安装向导用例。
type Usecase struct {
	be       Backend
	localDSN string
	needTok  bool

	prefill *Prefill // 已配置的数据库连接信息（回填用）

	testSem chan struct{} // 全局同时只允许一个检测

	mu      sync.Mutex
	state   string
	phase   string
	message string
	applied int
	total   int
}

// New 创建用例。localDSN 为部署提供的内置数据库连接串（可空），tokenRequired 表示接口需要安装令牌。
func New(be Backend, localDSN string, tokenRequired bool) *Usecase {
	return &Usecase{be: be, localDSN: localDSN, needTok: tokenRequired, state: StateIdle, testSem: make(chan struct{}, 1)}
}

// SetPrefill 设置已配置的数据库连接串，用于向导页面回填；无法解析时忽略。
func (u *Usecase) SetPrefill(dsn string) {
	pu, err := url.Parse(dsn)
	if err != nil || (pu.Scheme != "postgres" && pu.Scheme != "postgresql") || pu.Hostname() == "" {
		return
	}
	pf := &Prefill{Host: pu.Hostname(), Port: 5432, Database: strings.TrimPrefix(pu.Path, "/"), SSLMode: "prefer"}
	if p, err := strconv.Atoi(pu.Port()); err == nil {
		pf.Port = p
	}
	var pw string
	if pu.User != nil {
		pf.User = pu.User.Username()
		pw, _ = pu.User.Password()
	}
	if m := pu.Query().Get("sslmode"); sslModes[m] {
		pf.SSLMode = m
	}
	pf.Password = pw
	u.prefill = pf
}

// Status 当前安装状态（安装模式下 Initialized 恒为 false）。
func (u *Usecase) Status() Status {
	u.mu.Lock()
	defer u.mu.Unlock()
	return Status{
		State: u.state, Phase: u.phase, Message: u.message,
		MigrationApplied: u.applied, MigrationTotal: u.total,
		LocalDatabaseAvailable: u.localDSN != "", TokenRequired: u.needTok,
		Prefill: u.prefill, SessionSecret: u.be.CurrentSessionSecret(), Email: u.be.CurrentEmail(),
	}
}

// resolveSessionSecret 得到最终使用的会话密钥：留空沿用已有值或随机生成；否则使用用户输入。
func (u *Usecase) resolveSessionSecret(in string) (string, error) {
	cur := u.be.CurrentSessionSecret()
	switch {
	case in == "":
		if cur != "" {
			return cur, nil
		}
		return secret.RandomHex(32)
	case len(in) < 16:
		return "", apperr.BadRequest("会话密钥长度不能少于 16 个字符")
	}
	return in, nil
}

var sslModes = map[string]bool{"disable": true, "allow": true, "prefer": true, "require": true, "verify-ca": true, "verify-full": true}

// buildDSN 校验输入并得到连接串。local 只使用部署提供的连接串，忽略请求中的连接字段。
func (u *Usecase) buildDSN(in Input) (dsn, password string, err error) {
	switch in.DBType {
	case DBLocal:
		if u.localDSN == "" {
			return "", "", apperr.BadRequest("当前部署未提供内置数据库，请选择远程数据库")
		}
		return u.localDSN, passwordOf(u.localDSN), nil
	case DBRemote:
		host := strings.TrimSpace(in.Host)
		if host == "" || strings.ContainsAny(host, "/?#@ \t\r\n") {
			return "", "", apperr.BadRequest("数据库地址不合法")
		}
		if in.Port < 1 || in.Port > 65535 {
			return "", "", apperr.BadRequest("端口必须在 1-65535 之间")
		}
		if strings.TrimSpace(in.User) == "" || strings.TrimSpace(in.Database) == "" {
			return "", "", apperr.BadRequest("数据库用户与名称必填")
		}
		password = in.Password
		ssl := in.SSLMode
		if ssl == "" {
			ssl = "prefer"
		}
		if !sslModes[ssl] {
			return "", "", apperr.BadRequest("SSL 模式不合法")
		}
		q := url.Values{}
		q.Set("sslmode", ssl)
		du := url.URL{
			Scheme:   "postgres",
			User:     url.UserPassword(strings.TrimSpace(in.User), password),
			Host:     net.JoinHostPort(host, strconv.Itoa(in.Port)),
			Path:     "/" + strings.TrimSpace(in.Database),
			RawQuery: q.Encode(),
		}
		return du.String(), password, nil
	default:
		return "", "", apperr.BadRequest("数据库类型必须为 local 或 remote")
	}
}

func databaseNameOf(dsn string) string {
	if pu, err := url.Parse(dsn); err == nil {
		return strings.TrimPrefix(pu.Path, "/")
	}
	return ""
}

func passwordOf(dsn string) string {
	if pu, err := url.Parse(dsn); err == nil && pu.User != nil {
		p, _ := pu.User.Password()
		return p
	}
	return ""
}

// evaluate 把检测事实判定为检查项列表。
func (u *Usecase) evaluate(r port.DBProbeResult, password, dbName, action string) TestResult {
	var cs []Check
	add := func(name, status, msg string) { cs = append(cs, Check{name, status, msg}) }

	if !r.Connected {
		msg := "无法连接数据库"
		switch {
		case r.DatabaseMissing:
			msg = "数据库不存在，请先创建该数据库"
		case r.ConnectErr != nil:
			msg = "无法连接数据库：" + mask.RedactError(r.ConnectErr, password)
		}
		add("connection", CheckFail, msg)
		return TestResult{OK: false, Checks: cs}
	}
	add("connection", CheckPass, "连接并认证成功")

	if r.ServerVersionNum >= minServerVersionNum {
		add("version", CheckPass, fmt.Sprintf("PostgreSQL 版本 %d 满足要求", r.ServerVersionNum/10000))
	} else {
		add("version", CheckFail, "PostgreSQL 版本过低，需要 13 及以上")
	}

	if r.IsSuperuser || r.BypassRLS {
		add("role", CheckFail, "该账号是超级用户或具有绕过行级安全的属性，行级安全将失效，请改用普通账号")
	} else {
		add("role", CheckPass, "账号为普通用户，行级安全有效")
	}

	if r.CanCreate {
		add("privilege", CheckPass, "账号拥有在目标库建表等对象的权限")
	} else {
		add("privilege", CheckFail, "账号缺少目标库默认模式的 CREATE 权限，无法执行迁移")
	}

	switch {
	case r.MigrationDirty && action == ActionSkip:
		add("state", CheckFail, "数据库迁移处于 dirty 状态，无法跳过初始化，请选择清空所有数据重新初始化")
	case r.MigrationDirty:
		add("state", CheckWarn, "数据库迁移处于 dirty 状态，只能选择清空所有数据重新初始化")
	case r.AdminCount > 0 && action == ActionReset:
		add("state", CheckWarn, "将清空该库中当前账号拥有的全部数据后重新初始化，此操作不可恢复")
	case r.AdminCount > 0 && action == ActionSkip:
		add("state", CheckWarn, "将沿用库内现有数据与管理员，不再创建管理员（仍会应用未执行的迁移）")
	case r.AdminCount > 0:
		add("state", CheckWarn, "数据库已初始化（已存在管理员用户），请选择：清空所有数据重新初始化，或跳过数据库初始化沿用现有数据")
	case r.AdminTableExists || r.MigrationTable:
		add("state", CheckWarn, "目标库已有迁移结构但没有管理员，将复用现有结构")
	default:
		add("state", CheckPass, "目标库为空")
	}

	if err := u.be.ConfigWritable(); err != nil {
		add("config", CheckFail, "无法写入配置目录，请为服务挂载可写的配置卷："+err.Error())
	} else {
		add("config", CheckPass, "配置目录可写")
	}

	ok := true
	for _, c := range cs {
		if c.Status == CheckFail {
			ok = false
		}
	}
	res := TestResult{OK: ok, Checks: cs, ExistingData: r.AdminCount > 0 || r.MigrationDirty, MigrationDirty: r.MigrationDirty}
	if res.ExistingData {
		res.DatabaseName = dbName
	}
	return res
}

// Test 执行数据库检测。同一时刻只允许一个检测在执行，忙时返回 429。
func (u *Usecase) Test(ctx context.Context, in Input) (TestResult, error) {
	dsn, pw, err := u.buildDSN(in)
	if err != nil {
		return TestResult{}, err
	}
	select {
	case u.testSem <- struct{}{}:
		defer func() { <-u.testSem }()
	default:
		return TestResult{}, apperr.New(429, "too_many_requests", "已有检测正在进行，请稍后重试")
	}
	return u.evaluate(u.be.Probe(ctx, dsn), pw, databaseNameOf(dsn), in.ExistingDataAction), nil
}

func (u *Usecase) set(state, phase, msg string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.state, u.phase, u.message = state, phase, msg
}

func (u *Usecase) fail(phase, msg string) { u.set(StateFailed, phase, msg) }

// Initialize 校验输入后异步执行初始化；已有初始化在执行时返回冲突。
func (u *Usecase) Initialize(in Input) error {
	in.AdminUsername = strings.TrimSpace(in.AdminUsername)
	if err := admin.ValidateCredentials(in.AdminUsername, in.AdminPassword); err != nil {
		return err
	}
	dsn, pw, err := u.buildDSN(in)
	if err != nil {
		return err
	}
	switch in.ExistingDataAction {
	case "", ActionSkip:
	case ActionReset:
		// 不可恢复的操作：服务端再次校验用户输入的库名，不依赖前端
		if name := databaseNameOf(dsn); name == "" || in.ResetConfirm != name {
			return apperr.BadRequest("请输入正确的数据库名以确认清空")
		}
	default:
		return apperr.BadRequest("已初始化数据库的处理方式必须为 reset 或 skip")
	}
	sessionSecret, err := u.resolveSessionSecret(in.SessionSecret)
	if err != nil {
		return apperr.As(err)
	}
	if err := validateEmail(in.Email); err != nil {
		return err
	}
	u.mu.Lock()
	if u.state == StateRunning || u.state == StateDone {
		u.mu.Unlock()
		return apperr.Conflict("初始化正在进行或已完成")
	}
	u.state, u.phase, u.message, u.applied, u.total = StateRunning, PhaseValidating, "", 0, 0
	u.mu.Unlock()

	go u.run(in, dsn, pw, sessionSecret)
	return nil
}

func (u *Usecase) run(in Input, dsn, pw, sessionSecret string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	// 先完成清理（关闭会话等）再报告终态，避免调用方在失败状态下仍看到未释放的资源
	if phase, msg := u.execute(ctx, in, dsn, pw, sessionSecret); phase != "" {
		u.fail(phase, msg)
		return
	}
	u.set(StateDone, PhaseActivating, "")
	slog.Info("首次安装完成，已切换为正常模式")
}

// execute 顺序执行各阶段；失败时返回失败阶段与脱敏信息，成功返回空阶段。
func (u *Usecase) execute(ctx context.Context, in Input, dsn, pw, sessionSecret string) (phase, msg string) {
	redact := func(err error) string { return mask.RedactError(err, pw, in.AdminPassword, sessionSecret) }

	// 校验：不信任此前的检测结果，重新检测
	probe := u.be.Probe(ctx, dsn)
	res := u.evaluate(probe, pw, databaseNameOf(dsn), in.ExistingDataAction)
	if res.OK && res.ExistingData && in.ExistingDataAction == "" {
		return PhaseValidating, "数据库已初始化，请选择清空所有数据重新初始化或跳过数据库初始化"
	}
	if !res.OK {
		var fails []string
		for _, c := range res.Checks {
			if c.Status == CheckFail {
				fails = append(fails, c.Message)
			}
		}
		return PhaseValidating, strings.Join(fails, "；")
	}

	u.set(StateRunning, PhaseConnecting, "")
	sess, err := u.be.Connect(ctx, dsn)
	if err != nil {
		return PhaseConnecting, redact(err)
	}
	defer sess.Close()

	if in.ExistingDataAction == ActionReset {
		u.set(StateRunning, PhaseResetting, "")
		if err := sess.Reset(ctx); err != nil {
			return PhaseResetting, "清空数据失败：" + redact(err)
		}
	}

	u.set(StateRunning, PhaseMigrating, "")
	if err := u.be.Migrate(dsn, func(a, t int) {
		u.mu.Lock()
		u.applied, u.total = a, t
		u.mu.Unlock()
	}); err != nil {
		return PhaseMigrating, redact(err)
	}

	if in.ExistingDataAction != ActionSkip {
		u.set(StateRunning, PhaseSeeding, "")
		hash, err := bcrypt.GenerateFromPassword([]byte(in.AdminPassword), bcrypt.DefaultCost)
		if err != nil {
			return PhaseSeeding, "密码处理失败"
		}
		if err := sess.SeedAdmin(ctx, in.AdminUsername, string(hash)); err != nil {
			return PhaseSeeding, redact(err)
		}

	}

	u.set(StateRunning, PhasePersisting, "")
	if err := u.be.Persist(dsn, sessionSecret, in.Email.Values()); err != nil {
		return PhasePersisting, "保存配置失败：" + redact(err)
	}

	u.set(StateRunning, PhaseActivating, "")
	if err := sess.Activate(ctx, sessionSecret); err != nil {
		return PhaseActivating, "配置已保存但切换失败，请重启服务后继续：" + redact(err)
	}
	return "", ""
}

// ErrInitialized 供实现 Session.SeedAdmin 的一方表示库中已有管理员。
var ErrInitialized = errors.New("数据库已初始化")

// validateEmail 邮件配置要么全空，要么地址、Key、发件人齐全，避免保存后只配一半而无法发信。
func validateEmail(e EmailInput) error {
	v := e.Values()
	if len(v) == 0 || (len(v) == 1 && v["EMAIL_FROM_NAME"] != "") {
		return nil
	}
	if v["EMAIL_ENDPOINT"] == "" || v["EMAIL_API_KEY"] == "" || v["EMAIL_FROM_ADDRESS"] == "" {
		return apperr.BadRequest("邮件服务需同时填写服务地址、API Key 和发件人邮箱，或全部留空")
	}
	if u, err := url.Parse(v["EMAIL_ENDPOINT"]); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return apperr.BadRequest("邮件服务地址必须是 http(s) 地址")
	}
	if a, err := mail.ParseAddress(v["EMAIL_FROM_ADDRESS"]); err != nil || a.Address != v["EMAIL_FROM_ADDRESS"] {
		return apperr.BadRequest("发件人邮箱格式不正确")
	}
	return nil
}
