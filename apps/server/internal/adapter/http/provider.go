package http

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/secret"
	"aione-llm-hub/server/internal/usecase/admin"
)

// ProviderDTO 供应商响应；凭证不回显明文。
type ProviderDTO struct {
	ID               int64     `json:"id"`
	Name             string    `json:"name"`
	Type             string    `json:"type"`
	BaseURL          string    `json:"baseUrl"`
	CredentialSet    bool      `json:"credentialSet"`
	CredentialMasked string    `json:"credentialMasked"`
	Status           string    `json:"status"`
	CreatedBy        string    `json:"createdBy"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

// ProviderRequest 创建/修改供应商；修改时 credential 为空表示不变，type 不可改。
type ProviderRequest struct {
	Name       string `json:"name" binding:"required"`
	Type       string `json:"type"`
	BaseURL    string `json:"baseUrl" binding:"required"`
	Credential string `json:"credential"`
}

// StatusRequest 启停请求。
type StatusRequest struct {
	Status string `json:"status" binding:"required"`
}

// ModelDTO 模型响应。
type ModelDTO struct {
	ID            int64          `json:"id"`
	ProviderID    int64          `json:"providerId"`
	Name          string         `json:"name"`
	ModelID       string         `json:"modelId"`
	TaskType      string         `json:"taskType"`
	ContextLength int32          `json:"contextLength"`
	Capabilities  []string       `json:"capabilities"`
	DefaultParams map[string]any `json:"defaultParams"`
	Pricing       domain.Pricing `json:"pricing"` // 单价（元 / 百万 token）
	Status        string         `json:"status"`
	CreatedBy     string         `json:"createdBy"`
	CreatedAt     time.Time      `json:"createdAt"`
	UpdatedAt     time.Time      `json:"updatedAt"`
}

// ModelRequest 创建/修改模型；修改时 providerId 与 modelId 不可改。
type ModelRequest struct {
	ProviderID    int64    `json:"providerId"`
	Name          string   `json:"name" binding:"required"`
	ModelID       string   `json:"modelId"`
	ContextLength int32    `json:"contextLength"`
	Capabilities  []string `json:"capabilities"`
	// DefaultParams 模型级默认调用参数；修改时省略表示保持不变，传 {} 表示清空
	DefaultParams map[string]any `json:"defaultParams"`
	// Pricing 单价（元 / 百万 token）；修改时省略表示保持不变；cacheHit / cacheWrite 为 null 表示同输入价
	Pricing *domain.Pricing `json:"pricing"`
}

func toProviderDTO(p *domain.Provider) ProviderDTO {
	masked := ""
	if p.Credential != "" {
		masked = secret.Mask(p.Credential, 3, 4)
	}
	return ProviderDTO{
		ID: p.ID, Name: p.Name, Type: p.Type, BaseURL: p.BaseURL,
		CredentialSet: p.Credential != "", CredentialMasked: masked,
		Status: p.Status, CreatedBy: p.CreatedBy, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

func toModelDTO(m *domain.Model) ModelDTO {
	return ModelDTO{
		ID: m.ID, ProviderID: m.ProviderID, Name: m.Name, ModelID: m.ModelID, TaskType: m.TaskType,
		ContextLength: m.ContextLength, Capabilities: m.Capabilities, DefaultParams: m.DefaultParams, Pricing: m.Pricing, Status: m.Status,
		CreatedBy: m.CreatedBy, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}

type providerHandler struct{ uc *admin.ProviderUsecase }

// listProviders 供应商列表
//
//	@Summary	供应商列表
//	@Tags		admin-provider
//	@Produce	json
//	@Success	200	{array}	ProviderDTO
//	@Router		/api/admin/providers [get]
func (h *providerHandler) listProviders(c *gin.Context) {
	items, err := h.uc.ListProviders(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]ProviderDTO, 0, len(items))
	for i := range items {
		out = append(out, toProviderDTO(&items[i]))
	}
	c.JSON(200, out)
}

// getProvider 供应商详情
//
//	@Summary	供应商详情
//	@Tags		admin-provider
//	@Produce	json
//	@Param		id	path		int	true	"供应商 ID"
//	@Success	200	{object}	ProviderDTO
//	@Failure	404	{object}	ErrorResponse
//	@Router		/api/admin/providers/{id} [get]
func (h *providerHandler) getProvider(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	p, err := h.uc.GetProvider(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toProviderDTO(p))
}

// CredentialDTO 供应商凭证明文，仅超级管理员可取。
type CredentialDTO struct {
	Credential string `json:"credential"`
}

// getProviderCredential 查看供应商凭证明文
//
//	@Summary	查看供应商凭证（仅超级管理员）
//	@Tags		admin-provider
//	@Produce	json
//	@Param		id	path		int	true	"供应商 ID"
//	@Success	200	{object}	CredentialDTO
//	@Failure	403	{object}	ErrorResponse
//	@Failure	404	{object}	ErrorResponse
//	@Router		/api/admin/providers/{id}/credential [get]
func (h *providerHandler) getProviderCredential(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	p, err := h.uc.RevealCredential(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, CredentialDTO{Credential: p.Credential})
}

// createProvider 创建供应商
//
//	@Summary	创建供应商
//	@Tags		admin-provider
//	@Accept		json
//	@Produce	json
//	@Param		body	body		ProviderRequest	true	"供应商"
//	@Success	201		{object}	ProviderDTO
//	@Failure	400		{object}	ErrorResponse
//	@Failure	409		{object}	ErrorResponse
//	@Router		/api/admin/providers [post]
func (h *providerHandler) createProvider(c *gin.Context) {
	var req ProviderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("name、type、baseUrl 必填"))
		return
	}
	p, err := h.uc.CreateProvider(c.Request.Context(), req.Name, req.Type, req.BaseURL, req.Credential)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, toProviderDTO(p))
}

// updateProvider 修改供应商
//
//	@Summary	修改供应商
//	@Tags		admin-provider
//	@Accept		json
//	@Produce	json
//	@Param		id		path		int				true	"供应商 ID"
//	@Param		body	body		ProviderRequest	true	"供应商"
//	@Success	200		{object}	ProviderDTO
//	@Failure	404		{object}	ErrorResponse
//	@Router		/api/admin/providers/{id} [put]
func (h *providerHandler) updateProvider(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req ProviderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("name、baseUrl 必填"))
		return
	}
	p, err := h.uc.UpdateProvider(c.Request.Context(), id, req.Name, req.BaseURL, req.Credential)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toProviderDTO(p))
}

// setProviderStatus 启停供应商
//
//	@Summary	启用/停用供应商
//	@Tags		admin-provider
//	@Accept		json
//	@Param		id		path	int				true	"供应商 ID"
//	@Param		body	body	StatusRequest	true	"状态 active/disabled"
//	@Success	204
//	@Router		/api/admin/providers/{id}/status [put]
func (h *providerHandler) setProviderStatus(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req StatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("status 必填"))
		return
	}
	if err := h.uc.SetProviderStatus(c.Request.Context(), id, req.Status); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}

// deleteProvider 删除供应商
//
//	@Summary	删除供应商
//	@Tags		admin-provider
//	@Param		id	path	int	true	"供应商 ID"
//	@Success	204
//	@Failure	409	{object}	ErrorResponse
//	@Router		/api/admin/providers/{id} [delete]
func (h *providerHandler) deleteProvider(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	if err := h.uc.DeleteProvider(c.Request.Context(), id); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}

// listModels 模型列表
//
//	@Summary	模型列表
//	@Tags		admin-provider
//	@Produce	json
//	@Param		providerId	query	int	false	"按供应商过滤"
//	@Success	200			{array}	ModelDTO
//	@Router		/api/admin/models [get]
func (h *providerHandler) listModels(c *gin.Context) {
	var pid *int64
	if raw := c.Query("providerId"); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			fail(c, apperr.BadRequest("providerId 非法"))
			return
		}
		pid = &v
	}
	items, err := h.uc.ListModels(c.Request.Context(), pid)
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]ModelDTO, 0, len(items))
	for i := range items {
		out = append(out, toModelDTO(&items[i]))
	}
	c.JSON(200, out)
}

// createModel 注册模型
//
//	@Summary	注册模型
//	@Tags		admin-provider
//	@Accept		json
//	@Produce	json
//	@Param		body	body		ModelRequest	true	"模型"
//	@Success	201		{object}	ModelDTO
//	@Failure	400		{object}	ErrorResponse
//	@Failure	409		{object}	ErrorResponse
//	@Router		/api/admin/models [post]
func (h *providerHandler) createModel(c *gin.Context) {
	var req ModelRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.ProviderID <= 0 {
		fail(c, apperr.BadRequest("providerId、name、modelId 必填"))
		return
	}
	m, err := h.uc.CreateModel(c.Request.Context(), req.ProviderID, req.Name, req.ModelID, req.ContextLength, req.Capabilities, req.DefaultParams, req.Pricing)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, toModelDTO(m))
}

// SyncModelsResponse 远端模型同步结果。
type SyncModelsResponse struct {
	Added    int `json:"added"`
	Existing int `json:"existing"`
}

// syncModels 加载远端模型
//
//	@Summary	加载远端模型（注册上游存在而本地缺失的模型）
//	@Tags		admin-provider
//	@Produce	json
//	@Param		id	path		int	true	"供应商 ID"
//	@Success	200	{object}	SyncModelsResponse
//	@Failure	400	{object}	ErrorResponse
//	@Failure	502	{object}	ErrorResponse
//	@Router		/api/admin/providers/{id}/sync-models [post]
func (h *providerHandler) syncModels(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	res, err := h.uc.SyncRemoteModels(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, SyncModelsResponse{Added: res.Added, Existing: res.Existing})
}

// TestModelResponse 模型连通性测试结果。
type TestModelResponse struct {
	OK        bool   `json:"ok"`
	LatencyMs int64  `json:"latencyMs"`
	Message   string `json:"message,omitempty"`
}

// testModel 测试模型连通性
//
//	@Summary	测试模型是否可用（发送一条极短请求）
//	@Tags		admin-provider
//	@Produce	json
//	@Param		id	path		int	true	"模型 ID"
//	@Success	200	{object}	TestModelResponse
//	@Failure	404	{object}	ErrorResponse
//	@Router		/api/admin/models/{id}/test [post]
func (h *providerHandler) testModel(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	res, err := h.uc.TestModel(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, TestModelResponse{OK: res.OK, LatencyMs: res.LatencyMs, Message: res.Message})
}

// updateModel 修改模型
//
//	@Summary	修改模型
//	@Tags		admin-provider
//	@Accept		json
//	@Produce	json
//	@Param		id		path		int				true	"模型 ID"
//	@Param		body	body		ModelRequest	true	"模型"
//	@Success	200		{object}	ModelDTO
//	@Router		/api/admin/models/{id} [put]
func (h *providerHandler) updateModel(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req ModelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("name 必填"))
		return
	}
	m, err := h.uc.UpdateModel(c.Request.Context(), id, req.Name, req.ContextLength, req.Capabilities, req.DefaultParams, req.Pricing)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toModelDTO(m))
}

// setModelStatus 启停模型
//
//	@Summary	启用/停用模型
//	@Tags		admin-provider
//	@Accept		json
//	@Param		id		path	int				true	"模型 ID"
//	@Param		body	body	StatusRequest	true	"状态 active/disabled"
//	@Success	204
//	@Router		/api/admin/models/{id}/status [put]
func (h *providerHandler) setModelStatus(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req StatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("status 必填"))
		return
	}
	if err := h.uc.SetModelStatus(c.Request.Context(), id, req.Status); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}

// BatchStatusRequest 批量启停请求。
type BatchStatusRequest struct {
	IDs    []int64 `json:"ids" binding:"required,min=1"`
	Status string  `json:"status" binding:"required"`
}

// setModelsStatus 批量启停模型
//
//	@Summary	批量启用/停用模型
//	@Tags		admin-provider
//	@Accept		json
//	@Param		body	body	BatchStatusRequest	true	"模型 ID 列表与状态"
//	@Success	204
//	@Router		/api/admin/models/status [put]
func (h *providerHandler) setModelsStatus(c *gin.Context) {
	var req BatchStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("ids 与 status 必填"))
		return
	}
	if err := h.uc.SetModelsStatus(c.Request.Context(), req.IDs, req.Status); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}

// ModelSceneUsageRequest 查询模型场景占用请求。
type ModelSceneUsageRequest struct {
	IDs []int64 `json:"ids" binding:"required,min=1"`
}

// ModelSceneUsageDTO 模型被场景当前生效版本使用的记录。
type ModelSceneUsageDTO struct {
	ModelID   int64  `json:"modelId"`
	SceneID   int64  `json:"sceneId"`
	VersionID int64  `json:"versionId"`
	TaskType  string `json:"taskType"`
	SceneCode string `json:"sceneCode"`
	SceneName string `json:"sceneName"`
	VersionNo int32  `json:"versionNo"`
	Fallback  bool   `json:"fallback"`
}

// modelSceneUsage 查询模型被哪些场景的生效版本使用
//
//	@Summary	模型占用检查（仅场景当前生效版本）
//	@Tags		admin-provider
//	@Accept		json
//	@Produce	json
//	@Param		body	body	ModelSceneUsageRequest	true	"模型 ID 列表"
//	@Success	200		{array}	ModelSceneUsageDTO
//	@Router		/api/admin/models/scene-usage [post]
func (h *providerHandler) modelSceneUsage(c *gin.Context) {
	var req ModelSceneUsageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("ids 必填"))
		return
	}
	items, err := h.uc.ModelSceneUsage(c.Request.Context(), req.IDs)
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]ModelSceneUsageDTO, 0, len(items))
	for _, it := range items {
		out = append(out, ModelSceneUsageDTO{ModelID: it.ModelID, SceneID: it.SceneID, VersionID: it.VersionID, TaskType: it.TaskType, SceneCode: it.SceneCode, SceneName: it.SceneName, VersionNo: it.VersionNo, Fallback: it.Fallback})
	}
	c.JSON(200, out)
}

// deleteModel 删除模型
//
//	@Summary	删除模型（被引用则返回 409）
//	@Tags		admin-provider
//	@Param		id	path	int	true	"模型 ID"
//	@Success	204
//	@Failure	409	{object}	ErrorResponse
//	@Router		/api/admin/models/{id} [delete]
func (h *providerHandler) deleteModel(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	if err := h.uc.DeleteModel(c.Request.Context(), id); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}

// ExportProvidersRequest 导出请求。
type ExportProvidersRequest struct {
	IDs []int64 `json:"ids" binding:"required"`
}

// exportProviders 导出供应商配置
//
//	@Summary	导出供应商配置（含明文凭证与模型启停状态）
//	@Tags		admin-provider
//	@Accept		json
//	@Produce	json
//	@Param		body	body		ExportProvidersRequest	true	"供应商 ID 列表"
//	@Success	200		{object}	admin.TransferData
//	@Router		/api/admin/providers/export [post]
func (h *providerHandler) exportProviders(c *gin.Context) {
	var req ExportProvidersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("ids 必填"))
		return
	}
	data, err := h.uc.ExportProviders(c.Request.Context(), req.IDs)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, data)
}

// importProviders 导入供应商配置
//
//	@Summary	导入供应商配置（同名覆盖更新，其余新建）
//	@Tags		admin-provider
//	@Accept		json
//	@Produce	json
//	@Param		body	body		admin.TransferData	true	"导出得到的配置"
//	@Success	200		{object}	admin.ImportResult
//	@Failure	400		{object}	ErrorResponse
//	@Router		/api/admin/providers/import [post]
func (h *providerHandler) importProviders(c *gin.Context) {
	var req admin.TransferData
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("导入内容不是合法的 JSON"))
		return
	}
	res, err := h.uc.ImportProviders(c.Request.Context(), &req)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, res)
}
