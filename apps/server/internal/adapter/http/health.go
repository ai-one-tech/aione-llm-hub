package http

import "github.com/gin-gonic/gin"

// HealthResponse 健康检查响应。
type HealthResponse struct {
	Status string `json:"status" example:"ok"`
}

// healthz 存活检查
//
//	@Summary	存活检查
//	@Tags		system
//	@Produce	json
//	@Success	200	{object}	HealthResponse
//	@Router		/healthz [get]
func healthz(c *gin.Context) {
	c.JSON(200, HealthResponse{Status: "ok"})
}
