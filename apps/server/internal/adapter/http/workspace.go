package http

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/usecase/admin"
)

// WorkspaceDTO 工作空间响应对象（与领域实体解耦）。
type WorkspaceDTO struct {
	ID        int64     `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ErrorResponse 统一错误响应。
type ErrorResponse struct {
	Message string `json:"message"`
}

type workspaceHandler struct {
	uc *admin.WorkspaceUsecase
}

// list 工作空间列表
//
//	@Summary	工作空间列表
//	@Tags		admin
//	@Produce	json
//	@Success	200	{array}		WorkspaceDTO
//	@Failure	500	{object}	ErrorResponse
//	@Router		/api/admin/workspaces [get]
func (h *workspaceHandler) list(c *gin.Context) {
	items, err := h.uc.List(c.Request.Context())
	if err != nil {
		slog.Error("list workspaces", "err", err)
		c.JSON(500, ErrorResponse{Message: "internal error"})
		return
	}
	out := make([]WorkspaceDTO, 0, len(items))
	for _, w := range items {
		out = append(out, WorkspaceDTO{
			ID: w.ID, Code: w.Code, Name: w.Name, CreatedBy: w.CreatedBy,
			CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt,
		})
	}
	c.JSON(200, out)
}
