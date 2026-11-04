package http

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/admin"
)

// WorkspaceMemberDTO 工作空间成员。
type WorkspaceMemberDTO struct {
	UserID      int64      `json:"userId"`
	Username    string     `json:"username"`
	DisplayName string     `json:"displayName"`
	Email       string     `json:"email"`
	Role        string     `json:"role"` // admin / member
	Status      string     `json:"status"`
	JoinedAt    time.Time  `json:"joinedAt"`
	LastLoginAt *time.Time `json:"lastLoginAt"`
}

// WorkspaceMembersResponse 成员列表；canManage 表示当前账号能否邀请/调整/移除成员。
type WorkspaceMembersResponse struct {
	CanManage bool                 `json:"canManage"`
	Members   []WorkspaceMemberDTO `json:"members"`
}

// SetMemberRoleRequest 调整成员角色。
type SetMemberRoleRequest struct {
	Role string `json:"role" binding:"required"`
}

// InvitationDTO 工作空间邀请（不含 token）。
type InvitationDTO struct {
	ID            int64      `json:"id"`
	Email         string     `json:"email"`
	Role          string     `json:"role"`
	Status        string     `json:"status"` // pending / expired
	InvitedBy     string     `json:"invitedBy"`
	ExpiresAt     time.Time  `json:"expiresAt"`
	LastSentAt    *time.Time `json:"lastSentAt"`
	LastSendError string     `json:"lastSendError"`
	CreatedAt     time.Time  `json:"createdAt"`
}

// InviteRequest 邀请成员；baseUrl 为浏览器当前站点地址，仅在系统设置未配置站点地址时用于拼接链接。
type InviteRequest struct {
	Email   string `json:"email" binding:"required"`
	Role    string `json:"role" binding:"required"`
	BaseURL string `json:"baseUrl"`
}

// ResendInvitationRequest 重发邀请。
type ResendInvitationRequest struct {
	BaseURL string `json:"baseUrl"`
}

// InviteResponse 创建/重发邀请的结果；emailSent=false 时可复制 inviteUrl 手动发送。
type InviteResponse struct {
	Invitation InvitationDTO `json:"invitation"`
	InviteURL  string        `json:"inviteUrl"`
	EmailSent  bool          `json:"emailSent"`
	SendError  string        `json:"sendError"`
}

// InvitationPreviewResponse 邀请预览。
type InvitationPreviewResponse struct {
	WorkspaceName string    `json:"workspaceName"`
	Email         string    `json:"email"`
	Role          string    `json:"role"`
	InvitedBy     string    `json:"invitedBy"`
	ExpiresAt     time.Time `json:"expiresAt"`
	UserExists    bool      `json:"userExists"`
}

// RegisterByInvitationRequest 凭邀请自助注册。
type RegisterByInvitationRequest struct {
	Username    string `json:"username" binding:"required"`
	DisplayName string `json:"displayName" binding:"required"`
	Password    string `json:"password" binding:"required"`
}

// AcceptInvitationResponse 接受邀请结果。
type AcceptInvitationResponse struct {
	WorkspaceID int64 `json:"workspaceId"`
}

func toInvitationDTO(i *domain.Invitation, now time.Time) InvitationDTO {
	return InvitationDTO{
		ID: i.ID, Email: i.Email, Role: i.Role, Status: i.Effective(now), InvitedBy: i.InvitedBy,
		ExpiresAt: i.ExpiresAt, LastSentAt: i.LastSentAt, LastSendError: i.LastSendError, CreatedAt: i.CreatedAt,
	}
}

func toInviteResponse(r *admin.InviteResult) InviteResponse {
	return InviteResponse{Invitation: toInvitationDTO(r.Invitation, time.Now()), InviteURL: r.InviteURL, EmailSent: r.EmailSent, SendError: r.SendError}
}

type teamHandler struct {
	uc   *admin.TeamUsecase
	auth *authHandler
}

// requireManage 仅超级管理员或该空间的 admin 成员可通过。
func (h *teamHandler) requireManage() gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := pathID(c)
		if !ok {
			return
		}
		role, err := h.uc.RoleOf(c.Request.Context(), callerID(c), callerIsSuper(c), id)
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

func pathInt(c *gin.Context, name string) (int64, bool) {
	v, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || v <= 0 {
		fail(c, apperr.BadRequest(name+" 非法"))
		return 0, false
	}
	return v, true
}

// listMembers 成员列表
//
//	@Summary	工作空间成员列表（空间成员与超级管理员可见）
//	@Tags		admin-workspace
//	@Produce	json
//	@Param		id	path		int	true	"工作空间 ID"
//	@Success	200	{object}	WorkspaceMembersResponse
//	@Failure	403	{object}	ErrorResponse
//	@Router		/api/admin/workspaces/{id}/members [get]
func (h *teamHandler) listMembers(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	role, err := h.uc.RoleOf(c.Request.Context(), callerID(c), callerIsSuper(c), id)
	if err != nil {
		fail(c, err)
		return
	}
	if role == "" {
		fail(c, apperr.Forbidden("无权访问该工作空间"))
		return
	}
	items, err := h.uc.Members(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]WorkspaceMemberDTO, 0, len(items))
	for _, m := range items {
		out = append(out, WorkspaceMemberDTO{
			UserID: m.UserID, Username: m.Username, DisplayName: m.DisplayName, Email: m.Email, Role: m.Role,
			Status: m.Status, JoinedAt: m.JoinedAt, LastLoginAt: m.LastLoginAt,
		})
	}
	c.JSON(200, WorkspaceMembersResponse{CanManage: admin.CanManageRole(role), Members: out})
}

// setMemberRole 调整成员角色
//
//	@Summary	调整工作空间成员角色
//	@Tags		admin-workspace
//	@Accept		json
//	@Param		id		path	int						true	"工作空间 ID"
//	@Param		userId	path	int						true	"用户 ID"
//	@Param		body	body	SetMemberRoleRequest	true	"角色"
//	@Success	204
//	@Failure	404	{object}	ErrorResponse
//	@Router		/api/admin/workspaces/{id}/members/{userId}/role [put]
func (h *teamHandler) setMemberRole(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	uid, ok := pathInt(c, "userId")
	if !ok {
		return
	}
	var req SetMemberRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("role 必填"))
		return
	}
	if err := h.uc.SetMemberRole(c.Request.Context(), id, callerID(c), uid, req.Role); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}

// removeMember 移除成员
//
//	@Summary	移除工作空间成员
//	@Tags		admin-workspace
//	@Param		id		path	int	true	"工作空间 ID"
//	@Param		userId	path	int	true	"用户 ID"
//	@Success	204
//	@Failure	404	{object}	ErrorResponse
//	@Router		/api/admin/workspaces/{id}/members/{userId} [delete]
func (h *teamHandler) removeMember(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	uid, ok := pathInt(c, "userId")
	if !ok {
		return
	}
	if err := h.uc.RemoveMember(c.Request.Context(), id, callerID(c), uid); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}

// listInvitations 待处理邀请
//
//	@Summary	工作空间待处理邀请
//	@Tags		admin-workspace
//	@Produce	json
//	@Param		id	path		int	true	"工作空间 ID"
//	@Success	200	{array}		InvitationDTO
//	@Router		/api/admin/workspaces/{id}/invitations [get]
func (h *teamHandler) listInvitations(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	items, err := h.uc.Invitations(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	now := time.Now()
	out := make([]InvitationDTO, 0, len(items))
	for i := range items {
		out = append(out, toInvitationDTO(&items[i], now))
	}
	c.JSON(200, out)
}

// invite 邀请成员
//
//	@Summary	邮箱邀请成员（邮件发送失败时仍返回邀请链接）
//	@Tags		admin-workspace
//	@Accept		json
//	@Produce	json
//	@Param		id		path		int				true	"工作空间 ID"
//	@Param		body	body		InviteRequest	true	"邀请"
//	@Success	201		{object}	InviteResponse
//	@Failure	400		{object}	ErrorResponse
//	@Failure	409		{object}	ErrorResponse
//	@Router		/api/admin/workspaces/{id}/invitations [post]
func (h *teamHandler) invite(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req InviteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("email 与 role 必填"))
		return
	}
	res, err := h.uc.Invite(c.Request.Context(), id, req.Email, req.Role, req.BaseURL)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, toInviteResponse(res))
}

// resendInvitation 重发邀请
//
//	@Summary	重发邀请（刷新链接与有效期）
//	@Tags		admin-workspace
//	@Accept		json
//	@Produce	json
//	@Param		id		path		int							true	"工作空间 ID"
//	@Param		invId	path		int							true	"邀请 ID"
//	@Param		body	body		ResendInvitationRequest		false	"站点地址"
//	@Success	200		{object}	InviteResponse
//	@Router		/api/admin/workspaces/{id}/invitations/{invId}/resend [post]
func (h *teamHandler) resendInvitation(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	invID, ok := pathInt(c, "invId")
	if !ok {
		return
	}
	var req ResendInvitationRequest
	_ = c.ShouldBindJSON(&req) // 请求体可选
	res, err := h.uc.Resend(c.Request.Context(), id, invID, req.BaseURL)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toInviteResponse(res))
}

// revokeInvitation 撤销邀请
//
//	@Summary	撤销邀请
//	@Tags		admin-workspace
//	@Param		id		path	int	true	"工作空间 ID"
//	@Param		invId	path	int	true	"邀请 ID"
//	@Success	204
//	@Router		/api/admin/workspaces/{id}/invitations/{invId} [delete]
func (h *teamHandler) revokeInvitation(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	invID, ok := pathInt(c, "invId")
	if !ok {
		return
	}
	if err := h.uc.Revoke(c.Request.Context(), id, invID); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}

// acceptInvitation 已登录账号接受邀请
//
//	@Summary	接受邀请（当前登录账号）
//	@Tags		admin-invitation
//	@Produce	json
//	@Param		token	path		string	true	"邀请 token"
//	@Success	200		{object}	AcceptInvitationResponse
//	@Failure	403		{object}	ErrorResponse
//	@Failure	410		{object}	ErrorResponse
//	@Router		/api/admin/invitations/{token}/accept [post]
func (h *teamHandler) acceptInvitation(c *gin.Context) {
	wsID, err := h.uc.Accept(c.Request.Context(), c.Param("token"), callerID(c))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, AcceptInvitationResponse{WorkspaceID: wsID})
}

// previewInvitation 邀请预览（公开）
//
//	@Summary	邀请预览（无需登录）
//	@Tags		admin-invitation
//	@Produce	json
//	@Param		token	path		string	true	"邀请 token"
//	@Success	200		{object}	InvitationPreviewResponse
//	@Failure	404		{object}	ErrorResponse
//	@Failure	410		{object}	ErrorResponse
//	@Router		/api/public/invitations/{token} [get]
func (h *teamHandler) previewInvitation(c *gin.Context) {
	p, err := h.uc.Preview(c.Request.Context(), c.Param("token"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, InvitationPreviewResponse{
		WorkspaceName: p.WorkspaceName, Email: p.Email, Role: p.Role, InvitedBy: p.InvitedBy, ExpiresAt: p.ExpiresAt, UserExists: p.UserExists,
	})
}

// registerByInvitation 凭邀请注册并登录（公开）
//
//	@Summary	凭邀请自助注册并登录
//	@Tags		admin-invitation
//	@Accept		json
//	@Produce	json
//	@Param		token	path		string						true	"邀请 token"
//	@Param		body	body		RegisterByInvitationRequest	true	"注册信息"
//	@Success	200		{object}	MeResponse
//	@Failure	409		{object}	ErrorResponse
//	@Router		/api/public/invitations/{token}/register [post]
func (h *teamHandler) registerByInvitation(c *gin.Context) {
	var req RegisterByInvitationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("用户名、姓名和密码必填"))
		return
	}
	user, err := h.uc.Register(c.Request.Context(), c.Param("token"), req.Username, req.DisplayName, req.Password)
	if err != nil {
		fail(c, err)
		return
	}
	h.auth.startSession(c, user.Username, user.IsSuper)
}
