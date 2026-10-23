package http

import (
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/secret"
	"aione-llm-hub/server/internal/usecase/admin"
)

// ApiKeyDTO 列表项：Key 已脱敏。
type ApiKeyDTO struct {
	ID             int64      `json:"id"`
	Name           string     `json:"name"`
	KeyMasked      string     `json:"keyMasked"`
	Status         string     `json:"status"`
	ExpireAt       *time.Time `json:"expireAt"`
	SceneWhitelist []string   `json:"sceneWhitelist"`
	LastUsedAt     *time.Time `json:"lastUsedAt"`
	CreatedBy      string     `json:"createdBy"`
	CreatedAt      time.Time  `json:"createdAt"`
}

// ApiKeyDetailDTO 详情/创建响应：含完整 Key。
type ApiKeyDetailDTO struct {
	ApiKeyDTO
	Key string `json:"key"`
}

// ApiKeyRequest 创建/修改 API Key。
type ApiKeyRequest struct {
	Name           string     `json:"name" binding:"required"`
	ExpireAt       *time.Time `json:"expireAt"`
	SceneWhitelist []string   `json:"sceneWhitelist"`
}

func maskKey(k string) string { return secret.Mask(k, 5, 4) }

func toApiKeyDTO(k *domain.ApiKey) ApiKeyDTO {
	return ApiKeyDTO{
		ID: k.ID, Name: k.Name, KeyMasked: maskKey(k.Key), Status: k.Status, ExpireAt: k.ExpireAt,
		SceneWhitelist: k.SceneWhitelist, LastUsedAt: k.LastUsedAt, CreatedBy: k.CreatedBy, CreatedAt: k.CreatedAt,
	}
}

type apiKeyHandler struct{ uc *admin.ApiKeyUsecase }

// list API Key 列表（脱敏）
//
//	@Summary	API Key 列表（脱敏）
//	@Tags		admin-apikey
//	@Produce	json
//	@Param		X-Workspace-Id	header	int	true	"当前工作空间"
//	@Success	200				{array}	ApiKeyDTO
//	@Router		/api/admin/api-keys [get]
func (h *apiKeyHandler) list(c *gin.Context) {
	items, err := h.uc.List(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]ApiKeyDTO, 0, len(items))
	for i := range items {
		out = append(out, toApiKeyDTO(&items[i]))
	}
	c.JSON(200, out)
}

// get API Key 详情（完整 Key）
//
//	@Summary	API Key 详情（含完整 Key）
//	@Tags		admin-apikey
//	@Produce	json
//	@Param		X-Workspace-Id	header		int	true	"当前工作空间"
//	@Param		id				path		int	true	"API Key ID"
//	@Success	200				{object}	ApiKeyDetailDTO
//	@Router		/api/admin/api-keys/{id} [get]
func (h *apiKeyHandler) get(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	k, err := h.uc.Get(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, ApiKeyDetailDTO{ApiKeyDTO: toApiKeyDTO(k), Key: k.Key})
}

// create 创建 API Key
//
//	@Summary	创建 API Key
//	@Tags		admin-apikey
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int				true	"当前工作空间"
//	@Param		body			body		ApiKeyRequest	true	"API Key"
//	@Success	201				{object}	ApiKeyDetailDTO
//	@Router		/api/admin/api-keys [post]
func (h *apiKeyHandler) create(c *gin.Context) {
	var req ApiKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("name 必填"))
		return
	}
	k, err := h.uc.Create(c.Request.Context(), req.Name, req.ExpireAt, req.SceneWhitelist)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, ApiKeyDetailDTO{ApiKeyDTO: toApiKeyDTO(k), Key: k.Key})
}

// update 修改 API Key
//
//	@Summary	修改 API Key（名称、过期时间、场景白名单）
//	@Tags		admin-apikey
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int				true	"当前工作空间"
//	@Param		id				path		int				true	"API Key ID"
//	@Param		body			body		ApiKeyRequest	true	"API Key"
//	@Success	200				{object}	ApiKeyDTO
//	@Router		/api/admin/api-keys/{id} [put]
func (h *apiKeyHandler) update(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req ApiKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("name 必填"))
		return
	}
	k, err := h.uc.Update(c.Request.Context(), id, req.Name, req.ExpireAt, req.SceneWhitelist)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toApiKeyDTO(k))
}

// setStatus 启停
//
//	@Summary	启用/停用 API Key
//	@Tags		admin-apikey
//	@Accept		json
//	@Param		X-Workspace-Id	header	int				true	"当前工作空间"
//	@Param		id				path	int				true	"API Key ID"
//	@Param		body			body	StatusRequest	true	"状态"
//	@Success	204
//	@Router		/api/admin/api-keys/{id}/status [put]
func (h *apiKeyHandler) setStatus(c *gin.Context) {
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
//	@Summary	删除 API Key
//	@Tags		admin-apikey
//	@Param		X-Workspace-Id	header	int	true	"当前工作空间"
//	@Param		id				path	int	true	"API Key ID"
//	@Success	204
//	@Router		/api/admin/api-keys/{id} [delete]
func (h *apiKeyHandler) remove(c *gin.Context) {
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
