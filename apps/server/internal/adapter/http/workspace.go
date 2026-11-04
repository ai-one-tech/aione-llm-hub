package http

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/admin"
)

// WorkspaceDTO 工作空间响应对象（与领域实体解耦）。
type WorkspaceDTO struct {
	ID        int64       `json:"id"`
	Code      string      `json:"code"`
	Name      string      `json:"name"`
	CreatedBy string      `json:"createdBy"`
	CreatedAt time.Time   `json:"createdAt"`
	UpdatedAt time.Time   `json:"updatedAt"`
	Members   []MemberRef `json:"members"` // 拥有该空间的用户（不含天然拥有全部空间的超级管理员）
	Role      string      `json:"role"`    // 当前账号在该空间的角色：super / admin / member（仅列表接口填充）
}

// MemberRef 工作空间成员简要引用。
type MemberRef struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
}

// SetMembersRequest 整体替换工作空间成员。
type SetMembersRequest struct {
	UserIDs []int64 `json:"userIds"`
}

// CreateWorkspaceRequest 创建工作空间。
type CreateWorkspaceRequest struct {
	Code string `json:"code" binding:"required"`
	Name string `json:"name" binding:"required"`
}

// UpdateWorkspaceRequest 修改工作空间（code 不可改）。
type UpdateWorkspaceRequest struct {
	Name string `json:"name" binding:"required"`
}

func toWorkspaceDTO(w *domain.Workspace, members []domain.AdminUser) WorkspaceDTO {
	refs := make([]MemberRef, 0, len(members))
	for _, m := range members {
		refs = append(refs, MemberRef{ID: m.ID, Username: m.Username, DisplayName: m.DisplayName})
	}
	return WorkspaceDTO{ID: w.ID, Code: w.Code, Name: w.Name, CreatedBy: w.CreatedBy, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt, Members: refs}
}

type workspaceHandler struct {
	uc   *admin.WorkspaceUsecase
	mem  *admin.MembershipUsecase
	team *admin.TeamUsecase
}

func pathID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, apperr.BadRequest("id 非法"))
		return 0, false
	}
	return id, true
}

// list 工作空间列表
//
//	@Summary	工作空间列表
//	@Tags		admin-workspace
//	@Produce	json
//	@Success	200	{array}		WorkspaceDTO
//	@Failure	401	{object}	ErrorResponse
//	@Router		/api/admin/workspaces [get]
func (h *workspaceHandler) list(c *gin.Context) {
	items, err := h.mem.ListWorkspaces(c.Request.Context(), callerID(c), callerIsSuper(c))
	if err != nil {
		fail(c, err)
		return
	}
	members := map[int64][]domain.AdminUser{}
	if callerIsSuper(c) { // 成员信息仅管理者可见
		if members, err = h.mem.MembersByWorkspace(c.Request.Context()); err != nil {
			fail(c, err)
			return
		}
	}
	roles := map[int64]string{}
	if !callerIsSuper(c) {
		if roles, err = h.team.RolesByUser(c.Request.Context(), callerID(c)); err != nil {
			fail(c, err)
			return
		}
	}
	out := make([]WorkspaceDTO, 0, len(items))
	for i := range items {
		dto := toWorkspaceDTO(&items[i], members[items[i].ID])
		if callerIsSuper(c) {
			dto.Role = domain.RoleSuper
		} else {
			dto.Role = roles[items[i].ID]
		}
		out = append(out, dto)
	}
	c.JSON(200, out)
}

// get 工作空间详情
//
//	@Summary	工作空间详情
//	@Tags		admin-workspace
//	@Produce	json
//	@Param		id	path		int	true	"工作空间 ID"
//	@Success	200	{object}	WorkspaceDTO
//	@Failure	404	{object}	ErrorResponse
//	@Router		/api/admin/workspaces/{id} [get]
func (h *workspaceHandler) get(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	w, err := h.uc.Get(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toWorkspaceDTO(w, nil))
}

// create 创建工作空间
//
//	@Summary	创建工作空间
//	@Tags		admin-workspace
//	@Accept		json
//	@Produce	json
//	@Param		body	body		CreateWorkspaceRequest	true	"工作空间"
//	@Success	201		{object}	WorkspaceDTO
//	@Failure	400		{object}	ErrorResponse
//	@Failure	409		{object}	ErrorResponse
//	@Router		/api/admin/workspaces [post]
func (h *workspaceHandler) create(c *gin.Context) {
	var req CreateWorkspaceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("code 与 name 必填"))
		return
	}
	w, err := h.uc.Create(c.Request.Context(), req.Code, req.Name)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, toWorkspaceDTO(w, nil))
}

// update 修改工作空间
//
//	@Summary	修改工作空间
//	@Tags		admin-workspace
//	@Accept		json
//	@Produce	json
//	@Param		id		path		int						true	"工作空间 ID"
//	@Param		body	body		UpdateWorkspaceRequest	true	"工作空间"
//	@Success	200		{object}	WorkspaceDTO
//	@Failure	404		{object}	ErrorResponse
//	@Router		/api/admin/workspaces/{id} [put]
func (h *workspaceHandler) update(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req UpdateWorkspaceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("name 必填"))
		return
	}
	w, err := h.uc.Update(c.Request.Context(), id, req.Name)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toWorkspaceDTO(w, nil))
}

// remove 删除工作空间（逻辑删除）
//
//	@Summary	删除工作空间
//	@Tags		admin-workspace
//	@Param		id	path	int	true	"工作空间 ID"
//	@Success	204
//	@Failure	404	{object}	ErrorResponse
//	@Router		/api/admin/workspaces/{id} [delete]
func (h *workspaceHandler) remove(c *gin.Context) {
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

// requireWorkspace 读取 X-Workspace-Id 并校验存在，注入 context；缺失 400、不存在 404。
func (h *workspaceHandler) requireWorkspace() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := c.GetHeader("X-Workspace-Id")
		if raw == "" {
			fail(c, apperr.BadRequest("缺少请求头 X-Workspace-Id"))
			return
		}
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			fail(c, apperr.BadRequest("X-Workspace-Id 非法"))
			return
		}
		if _, err := h.uc.Get(c.Request.Context(), id); err != nil {
			fail(c, err)
			return
		}
		ok, err := h.mem.CanAccess(c.Request.Context(), callerID(c), callerIsSuper(c), id)
		if err != nil {
			fail(c, err)
			return
		}
		if !ok {
			fail(c, apperr.Forbidden("无权访问该工作空间"))
			return
		}
		c.Request = c.Request.WithContext(reqctx.WithWorkspace(c.Request.Context(), id))
		c.Next()
	}
}

// setMembers 设置工作空间成员
//
//	@Summary	设置工作空间拥有的用户（整体替换）
//	@Tags		admin-workspace
//	@Accept		json
//	@Param		id		path	int					true	"工作空间 ID"
//	@Param		body	body	SetMembersRequest	true	"用户 ID 列表"
//	@Success	204
//	@Failure	400	{object}	ErrorResponse
//	@Failure	404	{object}	ErrorResponse
//	@Router		/api/admin/workspaces/{id}/members [put]
func (h *workspaceHandler) setMembers(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req SetMembersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("userIds 非法"))
		return
	}
	if err := h.mem.SetWorkspaceMembers(c.Request.Context(), id, req.UserIDs); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}
