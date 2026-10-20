// Package http 是 gin 适配层：路由、handler、中间件、DTO、swagger 注解。
package http

import (
	"time"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	"aione-llm-hub/server/internal/pkg/session"
	"aione-llm-hub/server/internal/usecase/admin"
)

// Deps 路由依赖，由组合根注入。
type Deps struct {
	Env            string
	SwaggerEnabled bool
	Workspace      *admin.WorkspaceUsecase
	Auth           *admin.AuthUsecase
	Provider       *admin.ProviderUsecase
	Scene          *admin.SceneUsecase
	SessionSecret  string
	SessionTTL     time.Duration
}

// NewRouter 构建 gin 引擎。
func NewRouter(d Deps) *gin.Engine {
	if d.Env == "prod" || d.Env == "uat" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery(), requestID(), accessLog())

	r.GET("/healthz", healthz)

	if d.SwaggerEnabled {
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}

	ah := &authHandler{
		uc: d.Auth, signer: session.NewSigner(d.SessionSecret), ttl: d.SessionTTL,
		secure: d.Env == "prod" || d.Env == "uat",
	}
	r.POST("/api/admin/auth/login", ah.login)

	api := r.Group("/api/admin", ah.requireSession())
	api.POST("/auth/logout", ah.logout)
	api.GET("/auth/me", ah.me)

	wh := &workspaceHandler{uc: d.Workspace}
	api.GET("/workspaces", wh.list)
	api.POST("/workspaces", wh.create)
	api.GET("/workspaces/:id", wh.get)
	api.PUT("/workspaces/:id", wh.update)
	api.DELETE("/workspaces/:id", wh.remove)

	ph := &providerHandler{uc: d.Provider}
	api.GET("/providers", ph.listProviders)
	api.POST("/providers", ph.createProvider)
	api.GET("/providers/:id", ph.getProvider)
	api.PUT("/providers/:id", ph.updateProvider)
	api.PUT("/providers/:id/status", ph.setProviderStatus)
	api.DELETE("/providers/:id", ph.deleteProvider)
	api.GET("/models", ph.listModels)
	api.POST("/models", ph.createModel)
	api.PUT("/models/:id", ph.updateModel)
	api.PUT("/models/:id/status", ph.setModelStatus)
	api.DELETE("/models/:id", ph.deleteModel)

	// 工作空间级资源：需要 X-Workspace-Id
	wsAPI := api.Group("", wh.requireWorkspace())
	sh := &sceneHandler{uc: d.Scene}
	wsAPI.GET("/scenes", sh.list)
	wsAPI.POST("/scenes", sh.create)
	wsAPI.GET("/scenes/:id", sh.get)
	wsAPI.PUT("/scenes/:id", sh.update)
	wsAPI.DELETE("/scenes/:id", sh.remove)
	wsAPI.GET("/scenes/:id/versions", sh.listVersions)
	wsAPI.POST("/scenes/:id/versions", sh.createVersion)
	wsAPI.GET("/scenes/:id/versions/compare", sh.compare)
	wsAPI.GET("/scenes/:id/versions/:vid", sh.getVersion)
	wsAPI.POST("/scenes/:id/versions/:vid/activate", sh.activate)
	wsAPI.POST("/scenes/:id/versions/:vid/archive", sh.archive)

	return r
}
