package http

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/pkg/apperr"
)

// ErrorResponse 统一错误响应。
type ErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func logFail(c *gin.Context, ae *apperr.Error) {
	slog.Error("request failed", "path", c.Request.URL.Path, "err", ae)
}

// fail 将错误写为统一响应；5xx 记录底层原因但不返回给客户端。
func fail(c *gin.Context, err error) {
	ae := apperr.As(err)
	if ae.Status >= 500 && ae.Code != SetupRequiredCode { // 安装模式下的 503 是预期行为，不记错误日志
		logFail(c, ae)
	}
	c.AbortWithStatusJSON(ae.Status, ErrorResponse{Code: ae.Code, Message: ae.Message})
}
