package http

import (
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/admin"
)

// McpTokenDTO 令牌列表项：仅含脱敏前缀，不含令牌值。
type McpTokenDTO struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	TokenPrefix string     `json:"tokenPrefix"`
	UserID      int64      `json:"userId"`
	Viewable    bool       `json:"viewable"` // 是否保存了密文（升级前创建的令牌为 false）；是否有权限查看另由接口判定
	Status      string     `json:"status"`
	ExpireAt    *time.Time `json:"expireAt"`
	LastUsedAt  *time.Time `json:"lastUsedAt"`
	CreatedBy   string     `json:"createdBy"`
	CreatedAt   time.Time  `json:"createdAt"`
}

// McpTokenCreatedDTO 创建响应：含完整令牌，仅此一次返回。
type McpTokenCreatedDTO struct {
	McpTokenDTO
	Token string `json:"token"`
}

// McpTokenRequest 创建 MCP 令牌。
type McpTokenRequest struct {
	Name     string     `json:"name" binding:"required"`
	ExpireAt *time.Time `json:"expireAt"`
}

func toMcpTokenDTO(t *domain.McpToken) McpTokenDTO {
	return McpTokenDTO{
		ID: t.ID, Name: t.Name, TokenPrefix: t.TokenPrefix, UserID: t.UserID, Viewable: t.Enc != "", Status: t.Status,
		ExpireAt: t.ExpireAt, LastUsedAt: t.LastUsedAt, CreatedBy: t.CreatedBy, CreatedAt: t.CreatedAt,
	}
}

type mcpTokenHandler struct {
	uc   *admin.McpTokenUsecase
	team *admin.TeamUsecase
}

// requireWorkspaceManage 仅超级管理员或当前工作空间（X-Workspace-Id）的管理员可通过；需在 requireWorkspace 之后。
func (h *mcpTokenHandler) requireWorkspaceManage() gin.HandlerFunc {
	return func(c *gin.Context) {
		ws, ok := reqctx.WorkspaceID(c.Request.Context())
		if !ok {
			fail(c, apperr.BadRequest("缺少工作空间"))
			return
		}
		role, err := h.team.RoleOf(c.Request.Context(), callerID(c), callerIsSuper(c), ws)
		if err != nil {
			fail(c, err)
			return
		}
		if !admin.CanManageRole(role) {
			fail(c, apperr.Forbidden("仅超级管理员或工作空间管理员可操作"))
			return
		}
		c.Next()
	}
}

// list 令牌列表
//
//	@Summary	MCP 令牌列表（脱敏）
//	@Tags		admin-mcp-token
//	@Produce	json
//	@Param		X-Workspace-Id	header	int	true	"当前工作空间"
//	@Success	200				{array}	McpTokenDTO
//	@Router		/api/admin/mcp-tokens [get]
func (h *mcpTokenHandler) list(c *gin.Context) {
	items, err := h.uc.List(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]McpTokenDTO, 0, len(items))
	for i := range items {
		out = append(out, toMcpTokenDTO(&items[i]))
	}
	c.JSON(200, out)
}

// create 创建令牌
//
//	@Summary	创建 MCP 令牌（完整令牌仅此一次返回）
//	@Tags		admin-mcp-token
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int				true	"当前工作空间"
//	@Param		body			body		McpTokenRequest	true	"令牌"
//	@Success	201				{object}	McpTokenCreatedDTO
//	@Router		/api/admin/mcp-tokens [post]
func (h *mcpTokenHandler) create(c *gin.Context) {
	var req McpTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("name 必填"))
		return
	}
	t, raw, err := h.uc.Create(c.Request.Context(), callerID(c), req.Name, req.ExpireAt)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, McpTokenCreatedDTO{McpTokenDTO: toMcpTokenDTO(t), Token: raw})
}

// McpTokenValueDTO 令牌完整值。
type McpTokenValueDTO struct {
	Token string `json:"token"`
}

// reveal 再次查看令牌
//
//	@Summary	再次查看 MCP 令牌完整值（仅令牌所属用户或超级管理员）
//	@Tags		admin-mcp-token
//	@Produce	json
//	@Param		X-Workspace-Id	header		int	true	"当前工作空间"
//	@Param		id				path		int	true	"令牌 ID"
//	@Success	200				{object}	McpTokenValueDTO
//	@Router		/api/admin/mcp-tokens/{id}/token [get]
func (h *mcpTokenHandler) reveal(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	raw, err := h.uc.Reveal(c.Request.Context(), callerID(c), callerIsSuper(c), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, McpTokenValueDTO{Token: raw})
}

// setStatus 启停
//
//	@Summary	启用/停用 MCP 令牌
//	@Tags		admin-mcp-token
//	@Accept		json
//	@Param		X-Workspace-Id	header	int				true	"当前工作空间"
//	@Param		id				path	int				true	"令牌 ID"
//	@Param		body			body	StatusRequest	true	"状态"
//	@Success	204
//	@Router		/api/admin/mcp-tokens/{id}/status [put]
func (h *mcpTokenHandler) setStatus(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req StatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("status 必填"))
		return
	}
	if err := h.uc.SetStatus(c.Request.Context(), id, req.Status); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}

// remove 删除
//
//	@Summary	删除 MCP 令牌
//	@Tags		admin-mcp-token
//	@Param		X-Workspace-Id	header	int	true	"当前工作空间"
//	@Param		id				path	int	true	"令牌 ID"
//	@Success	204
//	@Router		/api/admin/mcp-tokens/{id} [delete]
func (h *mcpTokenHandler) remove(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	if err := h.uc.Delete(c.Request.Context(), id); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}
