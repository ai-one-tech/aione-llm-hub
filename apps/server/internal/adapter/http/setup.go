package http

import (
	"crypto/sha256"
	"crypto/subtle"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/setup"
)

// SetupRequiredCode 安装模式下业务接口返回的错误码。
const SetupRequiredCode = "SETUP_REQUIRED"

const setupTokenHeader = "X-Setup-Token"

// SetupStatusResponse 安装状态，不含任何敏感信息。
type SetupStatusResponse struct {
	Initialized            bool   `json:"initialized"`
	State                  string `json:"state" enums:"idle,running,done,failed"`
	Phase                  string `json:"phase" enums:"validating,connecting,migrating,seeding,persisting,activating"`
	Message                string `json:"message"`
	MigrationApplied       int    `json:"migrationApplied"`
	MigrationTotal         int    `json:"migrationTotal"`
	LocalDatabaseAvailable bool   `json:"localDatabaseAvailable"`
	TokenRequired          bool   `json:"tokenRequired"`
	// DatabasePrefill 已配置 DATABASE_URL 时用于回填页面（含明文密码）
	DatabasePrefill *SetupPrefillDTO `json:"databasePrefill,omitempty"`
	// SessionSecret 已存在的会话密钥（回填用）
	SessionSecret string `json:"sessionSecret"`
	// Email 已配置的邮件服务（回填用）
	Email SetupEmailDTO `json:"email"`
}

// SetupEmailDTO 邮件服务配置（Resend 兼容）；全部留空表示不配置，验证码仅写入服务日志。
type SetupEmailDTO struct {
	Endpoint    string `json:"endpoint"`
	APIKey      string `json:"apiKey"`
	FromAddress string `json:"fromAddress"`
	FromName    string `json:"fromName"`
}

// SetupPrefillDTO 已配置的数据库连接信息（用于回填页面）。
type SetupPrefillDTO struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	Database string `json:"database"`
	SSLMode  string `json:"sslMode"`
}

// SetupDatabaseInput 数据库选择。dbType=local 时忽略其余连接字段。
type SetupDatabaseInput struct {
	DBType   string `json:"dbType" binding:"required" enums:"local,remote"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	Database string `json:"database"`
	SSLMode  string `json:"sslMode" enums:"disable,allow,prefer,require,verify-ca,verify-full"`
}

// SetupTestRequest 数据库检测请求。
type SetupTestRequest struct {
	SetupDatabaseInput
	// ExistingDataAction 已选择的处理方式（可选），用于让检测结果反映该选择
	ExistingDataAction string `json:"existingDataAction" enums:"reset,skip"`
}

// SetupInitializeRequest 初始化请求：管理员与数据库信息。
type SetupInitializeRequest struct {
	AdminUsername string `json:"adminUsername" binding:"required"`
	AdminPassword string `json:"adminPassword" binding:"required"`
	// SessionSecret 会话密钥：留空沿用已有值或自动生成
	SessionSecret string `json:"sessionSecret"`
	// Email 邮件服务（注册验证码）：可选，留空沿用已有配置
	Email SetupEmailDTO `json:"email"`
	// ExistingDataAction 目标库已初始化时的处理方式：reset 清空所有数据重新初始化，skip 跳过数据库初始化
	ExistingDataAction string `json:"existingDataAction" enums:"reset,skip"`
	// ResetConfirm 选择 reset 时必须输入的数据库名（不可恢复操作的二次确认）
	ResetConfirm string `json:"resetConfirm"`
	SetupDatabaseInput
}

// SetupCheckDTO 单个检测项。
type SetupCheckDTO struct {
	Name    string `json:"name"`
	Status  string `json:"status" enums:"pass,fail,warn"`
	Message string `json:"message"`
}

// SetupTestResponse 数据库检测结果。
type SetupTestResponse struct {
	Ok     bool            `json:"ok"`
	Checks []SetupCheckDTO `json:"checks"`
	// ExistingData 目标库已初始化，需要用户选择清空重来或跳过
	ExistingData bool `json:"existingData"`
	// MigrationDirty 迁移处于 dirty 状态：不允许跳过，只能清空
	MigrationDirty bool `json:"migrationDirty"`
	// DatabaseName 目标库名（仅 existingData 时给出），用于清空前的二次确认
	DatabaseName string `json:"databaseName"`
}

func toSetupStatus(s setup.Status) SetupStatusResponse {
	var pf *SetupPrefillDTO
	if s.Prefill != nil {
		p := *s.Prefill
		pf = &SetupPrefillDTO{Host: p.Host, Port: p.Port, User: p.User, Database: p.Database, SSLMode: p.SSLMode, Password: p.Password}
	}
	return SetupStatusResponse{
		DatabasePrefill: pf, SessionSecret: s.SessionSecret,
		Email:       SetupEmailDTO{Endpoint: s.Email.Endpoint, APIKey: s.Email.APIKey, FromAddress: s.Email.FromAddress, FromName: s.Email.FromName},
		Initialized: s.Initialized, State: s.State, Phase: s.Phase, Message: s.Message,
		MigrationApplied: s.MigrationApplied, MigrationTotal: s.MigrationTotal,
		LocalDatabaseAvailable: s.LocalDatabaseAvailable, TokenRequired: s.TokenRequired,
	}
}

func (d SetupDatabaseInput) toInput() setup.Input {
	return setup.Input{DBType: d.DBType, Host: d.Host, Port: d.Port, User: d.User, Password: d.Password, Database: d.Database, SSLMode: d.SSLMode}
}

// setupStatusInitialized 正常模式下的状态接口：恒为已初始化。
//
//	@Summary	安装状态（正常模式恒为已初始化）
//	@Tags		setup
//	@Produce	json
//	@Success	200	{object}	SetupStatusResponse
//	@Router		/api/setup/status [get]
func setupStatusInitialized(c *gin.Context) {
	c.JSON(200, SetupStatusResponse{Initialized: true, State: setup.StateDone})
}

type setupHandler struct{ uc *setup.Usecase }

// status 安装状态
//
//	@Summary	安装状态（安装模式）
//	@Tags		setup
//	@Produce	json
//	@Success	200	{object}	SetupStatusResponse
//	@Router		/api/setup/status [get]
func (h *setupHandler) status(c *gin.Context) {
	c.JSON(200, toSetupStatus(h.uc.Status()))
}

// testDatabase 检测数据库
//
//	@Summary	检测数据库连通性与权限（仅安装模式）
//	@Tags		setup
//	@Accept		json
//	@Produce	json
//	@Param		X-Setup-Token	header		string				false	"安装令牌（配置了 SETUP_TOKEN 时必填）"
//	@Param		body			body		SetupTestRequest	true	"数据库信息"
//	@Success	200				{object}	SetupTestResponse
//	@Failure	400				{object}	ErrorResponse
//	@Failure	403				{object}	ErrorResponse
//	@Failure	429				{object}	ErrorResponse
//	@Router		/api/setup/test-database [post]
func (h *setupHandler) testDatabase(c *gin.Context) {
	var req SetupTestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("请求体格式错误"))
		return
	}
	in := req.toInput()
	in.ExistingDataAction = req.ExistingDataAction
	res, err := h.uc.Test(c.Request.Context(), in)
	if err != nil {
		fail(c, err)
		return
	}
	out := SetupTestResponse{Ok: res.OK, ExistingData: res.ExistingData, MigrationDirty: res.MigrationDirty, DatabaseName: res.DatabaseName, Checks: make([]SetupCheckDTO, 0, len(res.Checks))}
	for _, ck := range res.Checks {
		out.Checks = append(out.Checks, SetupCheckDTO{Name: ck.Name, Status: ck.Status, Message: ck.Message})
	}
	c.JSON(200, out)
}

// initialize 开始初始化
//
//	@Summary	开始初始化（异步，经状态接口轮询进度；仅安装模式）
//	@Tags		setup
//	@Accept		json
//	@Produce	json
//	@Param		X-Setup-Token	header		string					false	"安装令牌（配置了 SETUP_TOKEN 时必填）"
//	@Param		body			body		SetupInitializeRequest	true	"管理员与数据库信息"
//	@Success	202				{object}	SetupStatusResponse
//	@Failure	400				{object}	ErrorResponse
//	@Failure	403				{object}	ErrorResponse
//	@Failure	409				{object}	ErrorResponse
//	@Failure	429				{object}	ErrorResponse
//	@Router		/api/setup/initialize [post]
func (h *setupHandler) initialize(c *gin.Context) {
	var req SetupInitializeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("请求体格式错误"))
		return
	}
	in := req.toInput()
	in.AdminUsername, in.AdminPassword, in.SessionSecret = req.AdminUsername, req.AdminPassword, req.SessionSecret
	in.ExistingDataAction, in.ResetConfirm = req.ExistingDataAction, req.ResetConfirm
	in.Email = setup.EmailInput{Endpoint: req.Email.Endpoint, APIKey: req.Email.APIKey, FromAddress: req.Email.FromAddress, FromName: req.Email.FromName}
	if err := h.uc.Initialize(in); err != nil {
		fail(c, err)
		return
	}
	c.JSON(202, toSetupStatus(h.uc.Status()))
}

// requireSetupToken 配置了令牌时要求请求携带正确令牌；使用恒定时间比较，错误时不触达任何数据库。
func requireSetupToken(token string) gin.HandlerFunc {
	want := sha256.Sum256([]byte(token))
	return func(c *gin.Context) {
		if token == "" {
			c.Next()
			return
		}
		got := sha256.Sum256([]byte(c.GetHeader(setupTokenHeader)))
		if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			fail(c, apperr.Forbidden("安装令牌错误或缺失"))
			return
		}
		c.Next()
	}
}

// ipLimiter 每个来源在窗口内最多 limit 次的固定窗口限流。
type ipLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	hits   map[string][]time.Time
	now    func() time.Time
}

func newIPLimiter(limit int, window time.Duration) *ipLimiter {
	return &ipLimiter{limit: limit, window: window, hits: map[string][]time.Time{}, now: time.Now}
}

func (l *ipLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	cut := now.Add(-l.window)
	for k, ts := range l.hits { // 顺带清理过期记录，避免 map 无限增长
		kept := ts[:0]
		for _, t := range ts {
			if t.After(cut) {
				kept = append(kept, t)
			}
		}
		if len(kept) == 0 {
			delete(l.hits, k)
		} else {
			l.hits[k] = kept
		}
	}
	if len(l.hits[key]) >= l.limit {
		return false
	}
	l.hits[key] = append(l.hits[key], now)
	return true
}

func (l *ipLimiter) middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !l.allow(c.ClientIP()) {
			fail(c, apperr.New(429, "too_many_requests", "请求过于频繁，请稍后重试"))
			return
		}
		c.Next()
	}
}

// SetupDeps 安装模式路由依赖。
type SetupDeps struct {
	Env        string
	Setup      *setup.Usecase
	Token      string
	WebDistDir string
}

// NewSetupRouter 构建安装模式的 gin 引擎：存活检查、安装接口、前端静态资源；
// 管理端与调用入口接口统一返回 503 + SETUP_REQUIRED，且不访问数据库。
func NewSetupRouter(d SetupDeps) *gin.Engine {
	if d.Env == "prod" || d.Env == "uat" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	_ = r.SetTrustedProxies(nil) // 限流按直连地址计，不信任可伪造的 X-Forwarded-For
	r.Use(gin.Recovery(), requestID(), accessLog())

	r.GET("/healthz", healthz)
	r.GET("/api/version", version)

	h := &setupHandler{uc: d.Setup}
	r.GET("/api/setup/status", h.status)
	guard := []gin.HandlerFunc{newIPLimiter(10, time.Minute).middleware(), requireSetupToken(d.Token)}
	r.POST("/api/setup/test-database", append(guard, h.testDatabase)...)
	r.POST("/api/setup/initialize", append(guard, h.initialize)...)

	required := func(c *gin.Context) {
		fail(c, apperr.New(503, SetupRequiredCode, "系统尚未完成初始化，请先完成安装向导"))
	}
	r.Any("/api/admin/*any", required)
	r.Any("/v1/*any", required)

	serveWeb(r, d.WebDistDir)
	return r
}
