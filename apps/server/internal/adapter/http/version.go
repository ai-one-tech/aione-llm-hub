package http

import (
	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/pkg/buildinfo"
)

// VersionResponse 构建版本信息。
type VersionResponse struct {
	Version   string `json:"version" example:"v1.2.3"`
	Commit    string `json:"commit" example:"abc1234"`
	BuildTime string `json:"buildTime" example:"2026-01-01T00:00:00Z"`
}

// version 返回构建时注入的版本信息（无需登录）
//
//	@Summary	版本信息
//	@Tags		system
//	@Produce	json
//	@Success	200	{object}	VersionResponse
//	@Router		/api/version [get]
func version(c *gin.Context) {
	c.JSON(200, VersionResponse{Version: buildinfo.Version, Commit: buildinfo.Commit, BuildTime: buildinfo.BuildTime})
}
