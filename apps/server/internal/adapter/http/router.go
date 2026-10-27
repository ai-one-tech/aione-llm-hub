// Package http 是 gin 适配层：路由、handler、中间件、DTO、swagger 注解。
package http

import (
	"time"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	"aione-llm-hub/server/internal/pkg/session"
	"aione-llm-hub/server/internal/usecase/admin"
	"aione-llm-hub/server/internal/usecase/eval"
	"aione-llm-hub/server/internal/usecase/gateway"
)

// Deps 路由依赖，由组合根注入。
type Deps struct {
	Env            string
	SwaggerEnabled bool
	Workspace      *admin.WorkspaceUsecase
	Auth           *admin.AuthUsecase
	User           *admin.UserUsecase
	Membership     *admin.MembershipUsecase
	Provider       *admin.ProviderUsecase
	Scene          *admin.SceneUsecase
	ApiKey         *admin.ApiKeyUsecase
	CallLog        *admin.CallLogUsecase
	Usage          *admin.UsageUsecase
	Gateway        *gateway.Service
	Settings       *admin.SettingsUsecase
	Playground     *admin.PlaygroundUsecase
	EvalDataset    *eval.DatasetUsecase
	EvalTask       *eval.TaskUsecase
	EvalReport     *eval.ReportUsecase
	MaxBodyBytes   func() int64 // 运行期可调
	GlobalDebug    func() bool  // 运行期可调；为 true 时网关入口对所有调用记录原始请求/响应日志（不改变响应内容）
	WebDistDir     string       // 前端构建产物目录，为空则不托管
	SessionSecret  string
	SessionTTL     func() time.Duration // 运行期可调
	CookieSecure   bool                 // 会话 Cookie 是否带 Secure 属性
}

// NewRouter 构建 gin 引擎。
func NewRouter(d Deps) *gin.Engine {
	if d.Env == "prod" || d.Env == "uat" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery(), requestID(), accessLog())

	r.GET("/healthz", healthz)
	r.GET("/api/version", version)
	r.GET("/api/setup/status", setupStatusInitialized) // 正常模式恒为已初始化；安装接口不在此注册

	if d.SwaggerEnabled {
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}

	// 调用入口：API Key 鉴权，不使用管理端会话
	gh := &gatewayHandler{svc: d.Gateway, maxBodyBytes: d.MaxBodyBytes, globalDebug: d.GlobalDebug}
	r.POST("/v1/chat/completions", gh.chatCompletions)
	r.POST("/v1/responses", gh.responses)
	r.POST("/v1/messages", gh.messages)
	r.GET("/v1/models", gh.models)
	r.GET("/v1/models/:model", gh.model)

	ah := &authHandler{
		uc: d.Auth, signer: session.NewSigner(d.SessionSecret), ttl: d.SessionTTL,
		secure: d.CookieSecure,
	}
	r.POST("/api/admin/auth/login", ah.login)

	api := r.Group("/api/admin", ah.requireSession())
	api.POST("/auth/logout", ah.logout)
	api.GET("/auth/me", ah.me)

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

	wh := &workspaceHandler{uc: d.Workspace, mem: d.Membership}
	api.GET("/workspaces", wh.list)
	api.POST("/workspaces", super, wh.create)
	api.GET("/workspaces/:id", wh.get)
	api.PUT("/workspaces/:id", super, wh.update)
	api.PUT("/workspaces/:id/members", super, wh.setMembers)
	api.DELETE("/workspaces/:id", super, wh.remove)

	ph := &providerHandler{uc: d.Provider}
	api.GET("/providers", ph.listProviders)
	api.POST("/providers", ph.createProvider)
	api.GET("/providers/:id", ph.getProvider)
	api.PUT("/providers/:id", ph.updateProvider)
	api.PUT("/providers/:id/status", ph.setProviderStatus)
	api.DELETE("/providers/:id", ph.deleteProvider)
	api.POST("/providers/:id/sync-models", ph.syncModels)
	api.GET("/models", ph.listModels)
	api.POST("/models", ph.createModel)
	api.PUT("/models/:id", ph.updateModel)
	api.PUT("/models/:id/status", ph.setModelStatus)
	api.DELETE("/models/:id", ph.deleteModel)
	api.POST("/models/:id/test", ph.testModel)

	// 工作空间级资源：需要 X-Workspace-Id
	wsAPI := api.Group("", wh.requireWorkspace())
	kh := &apiKeyHandler{uc: d.ApiKey}
	wsAPI.GET("/api-keys", kh.list)
	wsAPI.POST("/api-keys", kh.create)
	wsAPI.GET("/api-keys/:id", kh.get)
	wsAPI.PUT("/api-keys/:id", kh.update)
	wsAPI.PUT("/api-keys/:id/status", kh.setStatus)
	wsAPI.DELETE("/api-keys/:id", kh.remove)

	lh := &callLogHandler{uc: d.CallLog}
	wsAPI.GET("/call-logs", lh.search)
	wsAPI.GET("/call-logs/:id", lh.get)
	uh := &usageHandler{uc: d.Usage}
	wsAPI.GET("/usage/trend", uh.trend)
	wsAPI.GET("/usage/rank", uh.rank)

	pgh := &playgroundHandler{uc: d.Playground}
	wsAPI.GET("/playground/sessions", pgh.list)
	wsAPI.POST("/playground/sessions", pgh.create)
	wsAPI.GET("/playground/sessions/:id", pgh.get)
	wsAPI.PUT("/playground/sessions/:id", pgh.rename)
	wsAPI.DELETE("/playground/sessions/:id", pgh.remove)
	wsAPI.POST("/playground/sessions/:id/messages", pgh.append)

	sth := &settingsHandler{uc: d.Settings}
	api.GET("/settings", sth.list)
	api.PUT("/settings", sth.update)

	sh := &sceneHandler{uc: d.Scene}
	wsAPI.GET("/scenes", sh.list)
	wsAPI.POST("/scenes", sh.create)
	wsAPI.GET("/scenes/:id", sh.get)
	wsAPI.PUT("/scenes/:id", sh.update)
	wsAPI.DELETE("/scenes/:id", sh.remove)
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
