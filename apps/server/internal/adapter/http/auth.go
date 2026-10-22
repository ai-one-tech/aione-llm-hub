package http

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/pkg/session"
	"aione-llm-hub/server/internal/usecase/admin"
)

const sessionCookie = "aione_session"
const usernameKey = "username"

// LoginRequest 登录请求。
type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// MeResponse 当前账号信息。
type MeResponse struct {
	Username string `json:"username"`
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
	if err := h.uc.Login(c.Request.Context(), req.Username, req.Password); err != nil {
		fail(c, err)
		return
	}
	ttl := h.ttl()
	h.setCookie(c, h.signer.Issue(req.Username, ttl), int(ttl.Seconds()))
	c.JSON(200, MeResponse{Username: req.Username})
}

// logout 登出
//
//	@Summary	管理端登出
//	@Tags		admin-auth
//	@Success	204
//	@Router		/api/admin/auth/logout [post]
func (h *authHandler) logout(c *gin.Context) {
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
	c.JSON(200, MeResponse{Username: name.(string)})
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
		if err := h.uc.CheckActive(c.Request.Context(), name); err != nil {
			fail(c, err)
			return
		}
		c.Set(usernameKey, name)
		c.Request = c.Request.WithContext(reqctx.WithOperator(c.Request.Context(), name))
		c.Next()
	}
}
