package http

import (
	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/admin"
)

type registerHandler struct {
	uc   *admin.RegisterUsecase
	auth *authHandler
}

// SendCodeRequest 发送注册验证码请求。
type SendCodeRequest struct {
	Email string `json:"email" binding:"required"`
}

// VerifyCodeRequest 校验验证码请求。
type VerifyCodeRequest struct {
	Email string `json:"email" binding:"required"`
	Code  string `json:"code" binding:"required"`
}

// VerifyCodeResponse 校验结果：老用户已登录（isNewUser=false，Cookie 已下发）；新用户返回 registerToken。
type VerifyCodeResponse struct {
	IsNewUser     bool        `json:"isNewUser"`
	Me            *MeResponse `json:"me,omitempty"`
	RegisterToken string      `json:"registerToken,omitempty"`
}

// CompleteRegistrationRequest 完成注册请求。
type CompleteRegistrationRequest struct {
	RegisterToken string `json:"registerToken" binding:"required"`
	Username      string `json:"username" binding:"required"`
	Password      string `json:"password" binding:"required"`
}

// sendCode 发送验证码
//
//	@Summary	发送注册/登录验证码
//	@Tags		admin-auth
//	@Accept		json
//	@Param		body	body	SendCodeRequest	true	"邮箱"
//	@Success	204
//	@Failure	400	{object}	ErrorResponse
//	@Router		/api/admin/auth/register/send-code [post]
func (h *registerHandler) sendCode(c *gin.Context) {
	var req SendCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("邮箱必填"))
		return
	}
	if err := h.uc.SendCode(c.Request.Context(), req.Email); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}

// verifyCode 校验验证码
//
//	@Summary	校验验证码（老用户直接登录，新用户返回注册凭证）
//	@Tags		admin-auth
//	@Accept		json
//	@Produce	json
//	@Param		body	body		VerifyCodeRequest	true	"邮箱与验证码"
//	@Success	200		{object}	VerifyCodeResponse
//	@Failure	400		{object}	ErrorResponse
//	@Router		/api/admin/auth/register/verify-code [post]
func (h *registerHandler) verifyCode(c *gin.Context) {
	var req VerifyCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("邮箱和验证码必填"))
		return
	}
	res, err := h.uc.VerifyCode(c.Request.Context(), req.Email, req.Code)
	if err != nil {
		fail(c, err)
		return
	}
	if res.IsNewUser {
		c.JSON(200, VerifyCodeResponse{IsNewUser: true, RegisterToken: res.RegisterToken})
		return
	}
	h.auth.issueSession(c, res.User.Username)
	c.JSON(200, VerifyCodeResponse{Me: &MeResponse{Username: res.User.Username, IsSuper: res.User.IsSuper}})
}

// complete 完成注册
//
//	@Summary	完成注册并登录
//	@Tags		admin-auth
//	@Accept		json
//	@Produce	json
//	@Param		body	body		CompleteRegistrationRequest	true	"注册信息"
//	@Success	200		{object}	MeResponse
//	@Failure	400		{object}	ErrorResponse
//	@Router		/api/admin/auth/register/complete [post]
func (h *registerHandler) complete(c *gin.Context) {
	var req CompleteRegistrationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("注册凭证、用户名和密码必填"))
		return
	}
	user, err := h.uc.Complete(c.Request.Context(), req.RegisterToken, req.Username, req.Password)
	if err != nil {
		fail(c, err)
		return
	}
	h.auth.startSession(c, user.Username, user.IsSuper)
}
