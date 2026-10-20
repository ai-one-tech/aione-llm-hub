// Package http 是 gin 适配层：路由、handler、中间件、DTO、swagger 注解。
package http

import (
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	"aione-llm-hub/server/internal/usecase/admin"
)

// Deps 路由依赖，由组合根注入。
type Deps struct {
	Env            string
	SwaggerEnabled bool
	Workspace      *admin.WorkspaceUsecase
}

// NewRouter 构建 gin 引擎。
func NewRouter(d Deps) *gin.Engine {
	if d.Env == "prod" || d.Env == "uat" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery(), accessLog())

	r.GET("/healthz", healthz)

	if d.SwaggerEnabled {
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}

	api := r.Group("/api/admin")
	wh := &workspaceHandler{uc: d.Workspace}
	api.GET("/workspaces", wh.list)

	return r
}
