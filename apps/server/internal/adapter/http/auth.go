package http

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/pkg/session"
	"aione-llm-hub/server/internal/usecase/admin"
)

const sessionCookie = "aione_session"
const (
	usernameKey = "username"
	userIDKey   = "userID"
	isSuperKey  = "isSuper"
)

// LoginRequest 登录请求。
type LoginRequest struct {
	Username string `json:"username" binding:"required"` // 用户名或邮箱
	Password string `json:"password" binding:"required"`
}

// MeResponse 当前账号信息。
type MeResponse struct {
	Username string `json:"username"`
	IsSuper  bool   `json:"isSuper"`
	// 以下字段仅 /auth/me 返回
	UserID    string `json:"userId,omitempty"`
	Email     string `json:"email,omitempty"`
	ExpiresAt string `json:"expiresAt,omitempty"` // 会话过期时间（RFC3339）
}

// ChangePasswordRequest 修改本人密码。
type ChangePasswordRequest struct {
	OldPassword string `json:"oldPassword" binding:"required"`
	NewPassword string `json:"newPassword" binding:"required"`
}

type authHandler struct {
	uc     *admin.AuthUsecase
	signer *session.Signer
	ttl    func() time.Duration // 每次登录读取，仅影响新签发的会话
	secure bool
}

func (h *authHandler) setCookie(c *gin.Context, val string, maxAge int) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(sessionCookie, val, maxAge, "/", "", h.secure, true)
}

// login 登录
//
//	@Summary	管理端登录
//	@Tags		admin-auth
//	@Accept		json
//	@Produce	json
//	@Param		body	body		LoginRequest	true	"凭据"
//	@Success	200		{object}	MeResponse
//	@Failure	401		{object}	ErrorResponse
//	@Router		/api/admin/auth/login [post]
func (h *authHandler) login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("用户名和密码必填"))
		return
	}
	user, err := h.uc.Login(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		fail(c, err)
		return
	}
	// 以账号的真实用户名签发会话（输入可能是邮箱）
	h.startSession(c, user.Username, user.IsSuper)
}

// issueSession 签发会话 Cookie。
func (h *authHandler) issueSession(c *gin.Context, username string) {
	ttl := h.ttl()
	h.setCookie(c, h.signer.Issue(username, ttl), int(ttl.Seconds()))
}

// startSession 签发会话 Cookie 并返回当前账号信息。
func (h *authHandler) startSession(c *gin.Context, username string, isSuper bool) {
	h.issueSession(c, username)
	c.JSON(200, MeResponse{Username: username, IsSuper: isSuper})
}

// logout 登出
//
//	@Summary	管理端登出
//	@Tags		admin-auth
//	@Success	204
//	@Router		/api/admin/auth/logout [post]
func (h *authHandler) logout(c *gin.Context) {
	if name, ok := c.Get(usernameKey); ok {
		h.uc.RecordLogout(c.Request.Context(), name.(string))
	}
	h.setCookie(c, "", -1)
	c.Status(204)
}

// me 当前账号
//
//	@Summary	当前登录账号
//	@Tags		admin-auth
//	@Produce	json
//	@Success	200	{object}	MeResponse
//	@Failure	401	{object}	ErrorResponse
//	@Router		/api/admin/auth/me [get]
func (h *authHandler) me(c *gin.Context) {
	name, _ := c.Get(usernameKey)
	res := MeResponse{
		Username: name.(string), IsSuper: callerIsSuper(c),
		UserID: strconv.FormatInt(callerID(c), 10),
	}
	if u, err := h.uc.CheckActive(c.Request.Context(), res.Username); err == nil {
		res.Email = u.Email
	}
	if tok, err := c.Cookie(sessionCookie); err == nil {
		if _, exp, err := h.signer.VerifyExp(tok); err == nil {
			res.ExpiresAt = exp.Format(time.RFC3339)
		}
	}
	c.JSON(200, res)
}

// changePassword 修改本人密码
//
//	@Summary	修改当前账号密码
//	@Tags		admin-auth
//	@Accept		json
//	@Param		body	body	ChangePasswordRequest	true	"旧密码与新密码"
//	@Success	204
//	@Failure	400	{object}	ErrorResponse
//	@Router		/api/admin/auth/password [put]
func (h *authHandler) changePassword(c *gin.Context) {
	var req ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("旧密码和新密码必填"))
		return
	}
	if err := h.uc.ChangePassword(c.Request.Context(), callerID(c), req.OldPassword, req.NewPassword); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}

// requireSession 校验会话并把操作人注入 context。
func (h *authHandler) requireSession() gin.HandlerFunc {
	return func(c *gin.Context) {
		tok, err := c.Cookie(sessionCookie)
		if err != nil {
			fail(c, apperr.Unauthorized("未登录"))
			return
		}
		name, err := h.signer.Verify(tok)
		if err != nil {
			fail(c, apperr.Unauthorized("会话无效或已过期"))
			return
		}
		user, err := h.uc.CheckActive(c.Request.Context(), name)
		if err != nil {
			fail(c, err)
			return
		}
		c.Set(usernameKey, name)
		c.Set(userIDKey, user.ID)
		c.Set(isSuperKey, user.IsSuper)
		c.Request = c.Request.WithContext(withAuditCtx(reqctx.WithOperator(c.Request.Context(), name), c, "http", user.ID))
		c.Next()
	}
}

func callerIsSuper(c *gin.Context) bool {
	v, _ := c.Get(isSuperKey)
	b, _ := v.(bool)
	return b
}

func callerID(c *gin.Context) int64 {
	v, _ := c.Get(userIDKey)
	id, _ := v.(int64)
	return id
}

// requireSuper 仅超级管理员可访问（用户管理、工作空间增删改、成员分配）。
func requireSuper() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !callerIsSuper(c) {
			fail(c, apperr.Forbidden("仅超级管理员可操作"))
			return
		}
		c.Next()
	}
}
