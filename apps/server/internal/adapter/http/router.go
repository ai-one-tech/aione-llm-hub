// Package http 是 gin 适配层：路由、handler、中间件、DTO、swagger 注解。
package http

import (
	"time"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	"aione-llm-hub/server/internal/adapter/mcp"
	"aione-llm-hub/server/internal/infra/metrics"
	"aione-llm-hub/server/internal/pkg/session"
	"aione-llm-hub/server/internal/usecase/admin"
	"aione-llm-hub/server/internal/usecase/eval"
	"aione-llm-hub/server/internal/usecase/gateway"
)

// Deps 路由依赖，由组合根注入。
type Deps struct {
	Env            string
	SwaggerEnabled bool
	// CORSAllowedOrigins 允许跨域调用 /v1/* 的来源，为空则不启用，见 cors.go。
	CORSAllowedOrigins []string
	Workspace          *admin.WorkspaceUsecase
	Auth               *admin.AuthUsecase
	User               *admin.UserUsecase
	Register           *admin.RegisterUsecase
	Team               *admin.TeamUsecase
	Membership         *admin.MembershipUsecase
	Provider           *admin.ProviderUsecase
	Scene              *admin.SceneUsecase
	ApiKey             *admin.ApiKeyUsecase
	CallLog            *admin.CallLogUsecase
	Usage              *admin.UsageUsecase
	Realtime           *admin.RealtimeUsecase
	Gateway            *gateway.Service
	Settings           *admin.SettingsUsecase
	SQLConsole         *admin.SQLConsoleUsecase
	Audit              *admin.AuditUsecase
	McpToken           *admin.McpTokenUsecase
	McpServer          *mcp.Server // MCP 工具集；为空则不开放 /mcp
	Playground         *admin.PlaygroundUsecase
	EvalDataset        *eval.DatasetUsecase
	EvalTask           *eval.TaskUsecase
	EvalReport         *eval.ReportUsecase
	MaxBodyBytes       func() int64 // 运行期可调
	GlobalDebug        func() bool  // 运行期可调；为 true 时网关入口对所有调用记录原始请求/响应日志（不改变响应内容）
	WebDistDir         string       // 前端构建产物目录，为空则不托管
	SessionSecret      string
	SessionTTL         func() time.Duration   // 运行期可调
	CookieSecure       bool                   // 会话 Cookie 是否带 Secure 属性
	HTTPMetrics        *metrics.HTTPCollector // HTTP 层负载指标；为空则不统计
}

// NewRouter 构建 gin 引擎。
func NewRouter(d Deps) *gin.Engine {
	if d.Env == "prod" || d.Env == "uat" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery(), httpMetrics(d.HTTPMetrics), requestID(), auditContext(), accessLog(), cors(d.CORSAllowedOrigins))

	r.GET("/healthz", healthz)
	r.GET("/docs/usage.md", usageDocMarkdown) // 公开：无需登录，供 AI Agent 读取
	r.GET("/api/version", version)
	r.GET("/api/setup/status", setupStatusInitialized) // 正常模式恒为已初始化；安装接口不在此注册

	if d.SwaggerEnabled {
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}

	// 调用入口：API Key 鉴权，不使用管理端会话
	gh := &gatewayHandler{svc: d.Gateway, maxBodyBytes: d.MaxBodyBytes, globalDebug: d.GlobalDebug}
	r.POST("/v1/chat/completions", gh.chatCompletions)
	r.POST("/v1/embeddings", gh.embeddings)
	r.POST("/v1/responses", gh.responses)
	r.POST("/v1/messages", gh.messages)
	r.GET("/v1/models", gh.models)
	r.GET("/v1/models/:model", gh.model)

	// MCP 管理端点：Bearer 令牌鉴权（mcp_），不使用管理端会话
	if d.McpServer != nil {
		mh := &mcpHandler{srv: d.McpServer, auth: d.McpToken, maxBodyBytes: d.MaxBodyBytes}
		r.POST("/mcp", mh.post)
		r.GET("/mcp", mh.notAllowed)
		r.DELETE("/mcp", mh.notAllowed)
	}

	ah := &authHandler{
		uc: d.Auth, signer: session.NewSigner(d.SessionSecret), ttl: d.SessionTTL,
		secure: d.CookieSecure,
	}
	r.POST("/api/admin/auth/login", ah.login)
	rh := &registerHandler{uc: d.Register, auth: ah}
	r.POST("/api/admin/auth/register/send-code", rh.sendCode)
	r.POST("/api/admin/auth/register/verify-code", rh.verifyCode)
	r.POST("/api/admin/auth/register/complete", rh.complete)
	// 邀请落地：预览与凭邀请注册无需登录，token 即凭证
	th := &teamHandler{uc: d.Team, auth: ah}
	r.GET("/api/public/invitations/:token", th.previewInvitation)
	r.POST("/api/public/invitations/:token/register", th.registerByInvitation)

	api := r.Group("/api/admin", ah.requireSession())
	api.POST("/auth/logout", ah.logout)
	api.GET("/auth/me", ah.me)
	api.PUT("/auth/password", ah.changePassword)

	// 用户管理、工作空间增删改与成员分配仅超级管理员可用；工作空间列表按归属过滤
	super := requireSuper()
	usrh := &userHandler{uc: d.User, mem: d.Membership}
	api.GET("/users", super, usrh.list)
	api.POST("/users", super, usrh.create)
	api.PUT("/users/:id", super, usrh.update)
	api.PUT("/users/:id/password", super, usrh.resetPassword)
	api.PUT("/users/:id/status", super, usrh.setStatus)
	api.PUT("/users/:id/workspaces", super, usrh.setWorkspaces)
	api.DELETE("/users/:id", super, usrh.remove)

	wh := &workspaceHandler{uc: d.Workspace, mem: d.Membership, team: d.Team}
	api.GET("/workspaces", wh.list)
	api.POST("/workspaces", super, wh.create)
	api.GET("/workspaces/:id", wh.get)
	api.PUT("/workspaces/:id/members", super, wh.setMembers)

	// 成员与邀请：空间成员可查看成员，超级管理员与空间管理员可邀请/调整/移除
	manage := th.requireManage()
	// 编辑与删除：超级管理员或该空间的管理员
	api.PUT("/workspaces/:id", manage, wh.update)
	api.DELETE("/workspaces/:id", manage, wh.remove)
	api.GET("/workspaces/:id/members", th.listMembers)
	api.PUT("/workspaces/:id/members/:userId/role", manage, th.setMemberRole)
	api.DELETE("/workspaces/:id/members/:userId", manage, th.removeMember)
	api.GET("/workspaces/:id/invitations", manage, th.listInvitations)
	api.POST("/workspaces/:id/invitations", manage, th.invite)
	api.POST("/workspaces/:id/invitations/:invId/resend", manage, th.resendInvitation)
	api.DELETE("/workspaces/:id/invitations/:invId", manage, th.revokeInvitation)
	api.POST("/invitations/:token/accept", th.acceptInvitation)

	// 工作空间级资源：需要 X-Workspace-Id
	wsAPI := api.Group("", wh.requireWorkspace())
	ph := &providerHandler{uc: d.Provider}
	wsAPI.GET("/providers", ph.listProviders)
	wsAPI.POST("/providers", ph.createProvider)
	wsAPI.POST("/providers/export", ph.exportProviders)
	wsAPI.POST("/providers/import", ph.importProviders)
	wsAPI.GET("/providers/:id", ph.getProvider)
	wsAPI.GET("/providers/:id/credential", super, ph.getProviderCredential)
	wsAPI.PUT("/providers/:id", ph.updateProvider)
	wsAPI.PUT("/providers/:id/status", ph.setProviderStatus)
	wsAPI.DELETE("/providers/:id", ph.deleteProvider)
	wsAPI.POST("/providers/:id/sync-models", ph.syncModels)
	wsAPI.GET("/models", ph.listModels)
	wsAPI.POST("/models", ph.createModel)
	wsAPI.PUT("/models/:id", ph.updateModel)
	wsAPI.PUT("/models/:id/status", ph.setModelStatus)
	wsAPI.PUT("/models/status", ph.setModelsStatus)
	wsAPI.POST("/models/scene-usage", ph.modelSceneUsage)
	wsAPI.DELETE("/models/:id", ph.deleteModel)
	wsAPI.POST("/models/:id/test", ph.testModel)

	kh := &apiKeyHandler{uc: d.ApiKey}
	wsAPI.GET("/api-keys", kh.list)
	wsAPI.POST("/api-keys", kh.create)
	wsAPI.GET("/api-keys/:id", kh.get)
	wsAPI.PUT("/api-keys/:id", kh.update)
	wsAPI.PUT("/api-keys/:id/status", kh.setStatus)
	wsAPI.DELETE("/api-keys/:id", kh.remove)

	mth := &mcpTokenHandler{uc: d.McpToken, team: d.Team}
	mcpManage := mth.requireWorkspaceManage()
	wsAPI.GET("/mcp-tokens", mcpManage, mth.list)
	wsAPI.POST("/mcp-tokens", mcpManage, mth.create)
	wsAPI.GET("/mcp-tokens/:id/token", mcpManage, mth.reveal)
	wsAPI.PUT("/mcp-tokens/:id/status", mcpManage, mth.setStatus)
	wsAPI.DELETE("/mcp-tokens/:id", mcpManage, mth.remove)

	lh := &callLogHandler{uc: d.CallLog}
	wsAPI.GET("/call-logs", lh.search)
	wsAPI.GET("/call-logs/:id", lh.get)
	uh := &usageHandler{uc: d.Usage}
	wsAPI.GET("/usage/trend", uh.trend)
	wsAPI.GET("/usage/rank", uh.rank)
	wsAPI.GET("/usage/realtime", (&realtimeHandler{uc: d.Realtime}).get)

	pgh := &playgroundHandler{uc: d.Playground}
	wsAPI.GET("/playground/sessions", pgh.list)
	wsAPI.POST("/playground/sessions", pgh.create)
	wsAPI.GET("/playground/sessions/:id", pgh.get)
	wsAPI.PUT("/playground/sessions/:id", pgh.rename)
	wsAPI.DELETE("/playground/sessions/:id", pgh.remove)
	wsAPI.POST("/playground/sessions/:id/messages", pgh.append)

	sth := &settingsHandler{uc: d.Settings}
	api.GET("/settings", super, sth.list)
	api.PUT("/settings", super, sth.update)

	api.POST("/sql/exec", super, (&sqlConsoleHandler{uc: d.SQLConsole}).exec)

	// 审计日志：仅超级管理员可查看
	if d.Audit != nil {
		audh := &auditHandler{uc: d.Audit}
		api.GET("/audit-logs", super, audh.list)
		api.GET("/audit-logs/:id", super, audh.get)
	}

	sh := &sceneHandler{uc: d.Scene}
	wsAPI.GET("/scenes", sh.list)
	wsAPI.POST("/scenes", sh.create)
	wsAPI.GET("/scenes/:id", sh.get)
	wsAPI.PUT("/scenes/:id", sh.update)
	wsAPI.DELETE("/scenes/:id", sh.remove)
	wsAPI.POST("/scenes/export", sh.export)
	wsAPI.POST("/scenes/import", sh.importScenes)
	wsAPI.GET("/scenes/excel-template", sh.excelTemplate)
	wsAPI.POST("/scenes/export-excel", sh.exportExcel)
	wsAPI.POST("/scenes/import-excel/preview", sh.previewExcel)
	wsAPI.POST("/scenes/import-excel", sh.importExcel)
	wsAPI.POST("/scenes/:id/copy", sh.copy)
	wsAPI.GET("/scenes/:id/versions", sh.listVersions)
	wsAPI.POST("/scenes/:id/versions", sh.createVersion)
	wsAPI.GET("/scenes/:id/versions/compare", sh.compare)
	wsAPI.GET("/scenes/:id/versions/:vid", sh.getVersion)
	wsAPI.PUT("/scenes/:id/versions/:vid", sh.updateVersion)
	wsAPI.POST("/scenes/:id/versions/:vid/activate", sh.activate)
	wsAPI.POST("/scenes/:id/versions/:vid/archive", sh.archive)
	wsAPI.GET("/scenes/:id/activations", sh.listActivations)

	edh := &evalDatasetHandler{uc: d.EvalDataset}
	wsAPI.GET("/eval-datasets", edh.list)
	wsAPI.POST("/eval-datasets", edh.create)
	wsAPI.GET("/eval-datasets/:id", edh.get)
	wsAPI.PUT("/eval-datasets/:id", edh.update)
	wsAPI.DELETE("/eval-datasets/:id", edh.remove)
	wsAPI.GET("/eval-datasets/:id/items", edh.listItems)
	wsAPI.POST("/eval-datasets/:id/items", edh.addItem)
	wsAPI.POST("/eval-datasets/:id/items/from-logs", edh.fromLogs)
	wsAPI.PUT("/eval-datasets/:id/items/:itemId", edh.updateItem)
	wsAPI.DELETE("/eval-datasets/:id/items/:itemId", edh.removeItem)
	wsAPI.GET("/eval-datasets/:id/template", edh.template)
	wsAPI.POST("/eval-datasets/:id/import", edh.importExcel)

	eth := &evalTaskHandler{tasks: d.EvalTask, report: d.EvalReport}
	wsAPI.POST("/eval-tasks/estimate", eth.estimate)
	wsAPI.GET("/eval-tasks", eth.list)
	wsAPI.POST("/eval-tasks", eth.create)
	wsAPI.GET("/eval-tasks/:id", eth.get)
	wsAPI.DELETE("/eval-tasks/:id", eth.remove)
	wsAPI.POST("/eval-tasks/:id/start", eth.start)
	wsAPI.POST("/eval-tasks/:id/cancel", eth.cancel)
	wsAPI.GET("/eval-tasks/:id/report", eth.getReport)
	wsAPI.GET("/eval-tasks/:id/results", eth.results)
	wsAPI.PUT("/eval-tasks/:id/results/:resultId/score", eth.score)
	wsAPI.POST("/eval-tasks/:id/candidates/:candidateId/publish", eth.publish)

	serveWeb(r, d.WebDistDir)

	return r
}
