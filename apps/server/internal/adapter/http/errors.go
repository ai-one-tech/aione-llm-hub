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

// fail 将错误写为统一响应；5xx 记录底层原因但不返回给客户端。
func fail(c *gin.Context, err error) {
	ae := apperr.As(err)
	if ae.Status >= 500 {
		slog.Error("request failed", "path", c.Request.URL.Path, "err", ae)
	}
	c.AbortWithStatusJSON(ae.Status, ErrorResponse{Code: ae.Code, Message: ae.Message})
}
