package http

import (
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/admin"
)

// UserDTO 管理端用户（不含密码）。
type UserDTO struct {
	ID          int64          `json:"id"`
	Username    string         `json:"username"`
	DisplayName string         `json:"displayName"`
	IsSuper     bool           `json:"isSuper"`
	Workspaces  []WorkspaceRef `json:"workspaces"` // 拥有的工作空间；超级管理员为全部，此处为空
	Status      string         `json:"status"`
	LastLoginAt *time.Time     `json:"lastLoginAt"`
	CreatedBy   string         `json:"createdBy"`
	CreatedAt   time.Time      `json:"createdAt"`
	UpdatedAt   time.Time      `json:"updatedAt"`
}

// CreateUserRequest 创建用户。
type CreateUserRequest struct {
	Username    string `json:"username" binding:"required"`
	DisplayName string `json:"displayName" binding:"required"`
	Password    string `json:"password" binding:"required"`
}

// UpdateUserRequest 修改用户（用户名不可改）。
type UpdateUserRequest struct {
	DisplayName string `json:"displayName" binding:"required"`
}

// ResetPasswordRequest 重置密码。
type ResetPasswordRequest struct {
	Password string `json:"password" binding:"required"`
}

// WorkspaceRef 工作空间简要引用（用户列表展示用）。
type WorkspaceRef struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// SetWorkspacesRequest 整体替换用户可访问的工作空间。
type SetWorkspacesRequest struct {
	WorkspaceIDs []int64 `json:"workspaceIds"`
}

func toUserDTO(u *domain.AdminUser, ws []domain.Workspace) UserDTO {
	refs := make([]WorkspaceRef, 0, len(ws))
	for _, w := range ws {
		refs = append(refs, WorkspaceRef{ID: w.ID, Code: w.Code, Name: w.Name})
	}
	return UserDTO{
		ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, IsSuper: u.IsSuper, Workspaces: refs, Status: u.Status,
		LastLoginAt: u.LastLoginAt, CreatedBy: u.CreatedBy, CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
	}
}

type userHandler struct {
	uc  *admin.UserUsecase
	mem *admin.MembershipUsecase
}

// list 用户列表
//
//	@Summary	用户列表
//	@Tags		admin-user
//	@Produce	json
//	@Success	200	{array}		UserDTO
//	@Router		/api/admin/users [get]
func (h *userHandler) list(c *gin.Context) {
	items, err := h.uc.List(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	byUser, err := h.mem.WorkspacesByUser(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]UserDTO, 0, len(items))
	for i := range items {
		out = append(out, toUserDTO(&items[i], byUser[items[i].ID]))
	}
	c.JSON(200, out)
}

// create 创建用户
//
//	@Summary	创建用户
//	@Tags		admin-user
//	@Accept		json
//	@Produce	json
//	@Param		body	body		CreateUserRequest	true	"用户"
//	@Success	201		{object}	UserDTO
//	@Failure	400		{object}	ErrorResponse
//	@Failure	409		{object}	ErrorResponse
//	@Router		/api/admin/users [post]
func (h *userHandler) create(c *gin.Context) {
	var req CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("用户名、姓名、密码必填"))
		return
	}
	u, err := h.uc.Create(c.Request.Context(), req.Username, req.DisplayName, req.Password)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, toUserDTO(u, nil))
}

// update 修改用户
//
//	@Summary	修改用户姓名
//	@Tags		admin-user
//	@Accept		json
//	@Produce	json
//	@Param		id		path		int					true	"用户 ID"
//	@Param		body	body		UpdateUserRequest	true	"用户"
//	@Success	200		{object}	UserDTO
//	@Failure	404		{object}	ErrorResponse
//	@Router		/api/admin/users/{id} [put]
func (h *userHandler) update(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("姓名必填"))
		return
	}
	u, err := h.uc.Update(c.Request.Context(), id, req.DisplayName)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toUserDTO(u, nil))
}

// resetPassword 重置密码
//
//	@Summary	重置用户密码
//	@Tags		admin-user
//	@Accept		json
//	@Param		id		path	int						true	"用户 ID"
//	@Param		body	body	ResetPasswordRequest	true	"新密码"
//	@Success	204
//	@Failure	400	{object}	ErrorResponse
//	@Router		/api/admin/users/{id}/password [put]
func (h *userHandler) resetPassword(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("password 必填"))
		return
	}
	if err := h.uc.ResetPassword(c.Request.Context(), id, req.Password); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}

// setStatus 启停用户
//
//	@Summary	启用/停用用户
//	@Tags		admin-user
//	@Accept		json
//	@Param		id		path	int				true	"用户 ID"
//	@Param		body	body	StatusRequest	true	"状态"
//	@Success	204
//	@Failure	409	{object}	ErrorResponse
//	@Router		/api/admin/users/{id}/status [put]
func (h *userHandler) setStatus(c *gin.Context) {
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

// remove 删除用户
//
//	@Summary	删除用户
//	@Tags		admin-user
//	@Param		id	path	int	true	"用户 ID"
//	@Success	204
//	@Failure	409	{object}	ErrorResponse
//	@Router		/api/admin/users/{id} [delete]
func (h *userHandler) remove(c *gin.Context) {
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

// setWorkspaces 设置用户可访问的工作空间
//
//	@Summary	设置用户拥有的工作空间（整体替换）
//	@Tags		admin-user
//	@Accept		json
//	@Param		id		path	int						true	"用户 ID"
//	@Param		body	body	SetWorkspacesRequest	true	"工作空间 ID 列表"
//	@Success	204
//	@Failure	400	{object}	ErrorResponse
//	@Failure	404	{object}	ErrorResponse
//	@Router		/api/admin/users/{id}/workspaces [put]
func (h *userHandler) setWorkspaces(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req SetWorkspacesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("workspaceIds 非法"))
		return
	}
	if err := h.mem.SetUserWorkspaces(c.Request.Context(), id, req.WorkspaceIDs); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}
