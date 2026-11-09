package http

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/admin"
)

// SceneDTO Scene 响应。
type SceneDTO struct {
	ID                    int64      `json:"id"`
	SceneCode             string     `json:"sceneCode"`
	Name                  string     `json:"name"`
	Description           string     `json:"description"`
	TaskType              string     `json:"taskType"` // chat 推理 / embedding 嵌入，创建后不可修改
	Status                string     `json:"status"`
	ActiveVersionID       *int64     `json:"activeVersionId"`
	ActiveVersionNo       *int32     `json:"activeVersionNo"`       // 仅列表返回
	ActiveModelID         *int64     `json:"activeModelId"`         // 仅列表返回：生效版本的模型
	ActiveFallbackModelID *int64     `json:"activeFallbackModelId"` // 仅列表返回：生效版本的降级模型
	ActivatedBy           string     `json:"activatedBy"`
	ActivatedAt           *time.Time `json:"activatedAt"`
	CreatedBy             string     `json:"createdBy"`
	CreatedAt             time.Time  `json:"createdAt"`
	UpdatedAt             time.Time  `json:"updatedAt"`
}

// SceneRequest 创建/修改 Scene。
type SceneRequest struct {
	SceneCode   string `json:"sceneCode"` // 创建时可选，留空由后端生成 10 位小写字母；修改时留空表示不变
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
	TaskType    string `json:"taskType"` // 创建时可选 chat（默认）/ embedding；创建后不可修改，修改时传入不同值返回 400
}

// SceneVersionDTO 版本响应。
type SceneVersionDTO struct {
	ID              int64                  `json:"id"`
	SceneID         int64                  `json:"sceneId"`
	VersionNo       int32                  `json:"versionNo"`
	PromptTemplate  []domain.PromptMessage `json:"promptTemplate"`
	VariableDefs    []domain.VariableDef   `json:"variableDefs"`
	Params          map[string]any         `json:"params"`
	ModelID         int64                  `json:"modelId"`
	FallbackModelID *int64                 `json:"fallbackModelId"`
	TimeoutMs       int32                  `json:"timeoutMs"`
	RetryTimes      int32                  `json:"retryTimes"`
	Status          string                 `json:"status"`
	Remark          string                 `json:"remark"`
	CreatedBy       string                 `json:"createdBy"`
	CreatedAt       time.Time              `json:"createdAt"`
	// ChangedFields 相对上一版本变化的字段（仅版本列表返回；首个版本为空）
	ChangedFields []string `json:"changedFields"`
}

// SceneActivationDTO 生效版本切换事件。
type SceneActivationDTO struct {
	ID            int64     `json:"id"`
	FromVersionID *int64    `json:"fromVersionId"`
	ToVersionID   int64     `json:"toVersionId"`
	Operator      string    `json:"operator"`
	CreatedAt     time.Time `json:"createdAt"`
}

// SceneVersionRequest 新建版本。
type SceneVersionRequest struct {
	PromptTemplate  []domain.PromptMessage `json:"promptTemplate"` // 推理场景必填；嵌入场景忽略
	VariableDefs    []domain.VariableDef   `json:"variableDefs"`
	Params          map[string]any         `json:"params"`
	ModelID         int64                  `json:"modelId" binding:"required"`
	FallbackModelID *int64                 `json:"fallbackModelId"`
	TimeoutMs       int32                  `json:"timeoutMs"`
	RetryTimes      int32                  `json:"retryTimes"`
	Remark          string                 `json:"remark"`
	// ExpectedLatestVersionID 乐观锁：编辑时所见的最新版本 ID（0 表示尚无版本）；与当前不一致返回 409
	ExpectedLatestVersionID *int64 `json:"expectedLatestVersionId"`
}

// VersionCompareResponse 版本对比结果。
type VersionCompareResponse struct {
	A     SceneVersionDTO     `json:"a"`
	B     SceneVersionDTO     `json:"b"`
	Diffs []admin.VersionDiff `json:"diffs"`
}

func toSceneDTO(s *domain.Scene) SceneDTO {
	return SceneDTO{
		ID: s.ID, SceneCode: s.Code, Name: s.Name, Description: s.Description, TaskType: s.TaskType, Status: s.Status,
		ActiveVersionID: s.ActiveVersionID, ActiveVersionNo: s.ActiveVersionNo, ActiveModelID: s.ActiveModelID, ActiveFallbackModelID: s.ActiveFallbackModelID, ActivatedBy: s.ActivatedBy, ActivatedAt: s.ActivatedAt,
		CreatedBy: s.CreatedBy, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}

func toVersionDTO(v *domain.SceneVersion) SceneVersionDTO {
	return SceneVersionDTO{
		ID: v.ID, SceneID: v.SceneID, VersionNo: v.VersionNo, PromptTemplate: v.Messages,
		VariableDefs: v.Variables, Params: v.Params, ModelID: v.ModelID, FallbackModelID: v.FallbackModelID,
		TimeoutMs: v.TimeoutMS, RetryTimes: v.RetryTimes, Status: v.Status, Remark: v.Remark,
		CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt,
	}
}

type sceneHandler struct{ uc *admin.SceneUsecase }

func versionParam(c *gin.Context) (int64, bool) {
	v, err := strconv.ParseInt(c.Param("vid"), 10, 64)
	if err != nil || v <= 0 {
		fail(c, apperr.BadRequest("版本 ID 非法"))
		return 0, false
	}
	return v, true
}

// list Scene 列表
//
//	@Summary	Scene 列表
//	@Tags		admin-scene
//	@Produce	json
//	@Param		X-Workspace-Id	header	int	true	"当前工作空间"
//	@Success	200				{array}	SceneDTO
//	@Router		/api/admin/scenes [get]
func (h *sceneHandler) list(c *gin.Context) {
	items, err := h.uc.List(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]SceneDTO, 0, len(items))
	for i := range items {
		out = append(out, toSceneDTO(&items[i]))
	}
	c.JSON(200, out)
}

// get Scene 详情
//
//	@Summary	Scene 详情
//	@Tags		admin-scene
//	@Produce	json
//	@Param		X-Workspace-Id	header		int	true	"当前工作空间"
//	@Param		id				path		int	true	"Scene ID"
//	@Success	200				{object}	SceneDTO
//	@Router		/api/admin/scenes/{id} [get]
func (h *sceneHandler) get(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	s, err := h.uc.Get(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toSceneDTO(s))
}

// create 创建 Scene
//
//	@Summary	创建 Scene
//	@Tags		admin-scene
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int				true	"当前工作空间"
//	@Param		body			body		SceneRequest	true	"Scene"
//	@Success	201				{object}	SceneDTO
//	@Failure	409				{object}	ErrorResponse
//	@Router		/api/admin/scenes [post]
func (h *sceneHandler) create(c *gin.Context) {
	var req SceneRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("name 必填"))
		return
	}
	s, err := h.uc.Create(c.Request.Context(), req.SceneCode, req.Name, req.Description, req.TaskType)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, toSceneDTO(s))
}

// update 修改 Scene
//
//	@Summary	修改 Scene
//	@Tags		admin-scene
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int				true	"当前工作空间"
//	@Param		id				path		int				true	"Scene ID"
//	@Param		body			body		SceneRequest	true	"Scene"
//	@Success	200				{object}	SceneDTO
//	@Router		/api/admin/scenes/{id} [put]
func (h *sceneHandler) update(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req SceneRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("name 必填"))
		return
	}
	s, err := h.uc.Update(c.Request.Context(), id, req.SceneCode, req.Name, req.Description, req.TaskType)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toSceneDTO(s))
}

// copy 复制 Scene
//
//	@Summary	复制 Scene（含全部版本，名称加「 副本」、编码加「_copy」）
//	@Tags		admin-scene
//	@Produce	json
//	@Param		X-Workspace-Id	header		int	true	"当前工作空间"
//	@Param		id				path		int	true	"Scene ID"
//	@Success	201				{object}	SceneDTO
//	@Failure	409				{object}	ErrorResponse
//	@Router		/api/admin/scenes/{id}/copy [post]
func (h *sceneHandler) copy(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	s, err := h.uc.Copy(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, toSceneDTO(s))
}

// remove 删除 Scene
//
//	@Summary	删除 Scene
//	@Tags		admin-scene
//	@Param		X-Workspace-Id	header	int	true	"当前工作空间"
//	@Param		id				path	int	true	"Scene ID"
//	@Success	204
//	@Router		/api/admin/scenes/{id} [delete]
func (h *sceneHandler) remove(c *gin.Context) {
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

// listVersions 版本列表
//
//	@Summary	Scene 版本列表
//	@Tags		admin-scene
//	@Produce	json
//	@Param		X-Workspace-Id	header	int	true	"当前工作空间"
//	@Param		id				path	int	true	"Scene ID"
//	@Success	200				{array}	SceneVersionDTO
//	@Router		/api/admin/scenes/{id}/versions [get]
func (h *sceneHandler) listVersions(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	items, err := h.uc.ListVersions(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	changes := admin.VersionChanges(items)
	out := make([]SceneVersionDTO, 0, len(items))
	for i := range items {
		dto := toVersionDTO(&items[i])
		dto.ChangedFields = changes[items[i].ID]
		out = append(out, dto)
	}
	c.JSON(200, out)
}

// listActivations 生效切换历史
//
//	@Summary	Scene 生效版本切换历史
//	@Tags		admin-scene
//	@Produce	json
//	@Param		X-Workspace-Id	header	int	true	"当前工作空间"
//	@Param		id				path	int	true	"Scene ID"
//	@Success	200				{array}	SceneActivationDTO
//	@Router		/api/admin/scenes/{id}/activations [get]
func (h *sceneHandler) listActivations(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	items, err := h.uc.ListActivations(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]SceneActivationDTO, 0, len(items))
	for _, a := range items {
		out = append(out, SceneActivationDTO{
			ID: a.ID, FromVersionID: a.FromVersionID, ToVersionID: a.ToVersionID, Operator: a.Operator, CreatedAt: a.CreatedAt,
		})
	}
	c.JSON(200, out)
}

// createVersion 新建版本
//
//	@Summary	新建 Scene 版本
//	@Tags		admin-scene
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int					true	"当前工作空间"
//	@Param		id				path		int					true	"Scene ID"
//	@Param		body			body		SceneVersionRequest	true	"版本配置"
//	@Success	201				{object}	SceneVersionDTO
//	@Failure	400				{object}	ErrorResponse
//	@Failure	409				{object}	ErrorResponse
//	@Router		/api/admin/scenes/{id}/versions [post]
func (h *sceneHandler) createVersion(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req SceneVersionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("modelId 必填"))
		return
	}
	v, err := h.uc.CreateVersion(c.Request.Context(), id, admin.VersionInput{
		Messages: req.PromptTemplate, Variables: req.VariableDefs, Params: req.Params, ModelID: req.ModelID,
		FallbackModelID: req.FallbackModelID, TimeoutMS: req.TimeoutMs, RetryTimes: req.RetryTimes, Remark: req.Remark,
		ExpectLatestVersionID: req.ExpectedLatestVersionID,
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, toVersionDTO(v))
}

// updateVersion 修改版本
//
//	@Summary	修改 Scene 版本（原地覆盖该版本，不生成新版本）
//	@Tags		admin-scene
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int					true	"当前工作空间"
//	@Param		id				path		int					true	"Scene ID"
//	@Param		vid				path		int					true	"版本 ID"
//	@Param		body			body		SceneVersionRequest	true	"版本配置"
//	@Success	200				{object}	SceneVersionDTO
//	@Failure	409				{object}	ErrorResponse
//	@Router		/api/admin/scenes/{id}/versions/{vid} [put]
func (h *sceneHandler) updateVersion(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	vid, ok := versionParam(c)
	if !ok {
		return
	}
	var req SceneVersionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("modelId 必填"))
		return
	}
	v, err := h.uc.UpdateVersion(c.Request.Context(), id, vid, admin.VersionInput{
		Messages: req.PromptTemplate, Variables: req.VariableDefs, Params: req.Params, ModelID: req.ModelID,
		FallbackModelID: req.FallbackModelID, TimeoutMS: req.TimeoutMs, RetryTimes: req.RetryTimes, Remark: req.Remark,
		ExpectLatestVersionID: req.ExpectedLatestVersionID,
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toVersionDTO(v))
}

// getVersion 版本详情
//
//	@Summary	Scene 版本详情
//	@Tags		admin-scene
//	@Produce	json
//	@Param		X-Workspace-Id	header		int	true	"当前工作空间"
//	@Param		id				path		int	true	"Scene ID"
//	@Param		vid				path		int	true	"版本 ID"
//	@Success	200				{object}	SceneVersionDTO
//	@Router		/api/admin/scenes/{id}/versions/{vid} [get]
func (h *sceneHandler) getVersion(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	vid, ok := versionParam(c)
	if !ok {
		return
	}
	v, err := h.uc.GetVersion(c.Request.Context(), id, vid)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toVersionDTO(v))
}

// activate 激活版本
//
//	@Summary	激活此版本（上线新版本或切回历史版本，均记录一条切换事件）
//	@Tags		admin-scene
//	@Param		X-Workspace-Id	header	int	true	"当前工作空间"
//	@Param		id				path	int	true	"Scene ID"
//	@Param		vid				path	int	true	"版本 ID"
//	@Success	204
//	@Failure	409	{object}	ErrorResponse
//	@Router		/api/admin/scenes/{id}/versions/{vid}/activate [post]
func (h *sceneHandler) activate(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	vid, ok := versionParam(c)
	if !ok {
		return
	}
	if err := h.uc.Activate(c.Request.Context(), id, vid); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}

// archive 归档版本
//
//	@Summary	归档版本
//	@Tags		admin-scene
//	@Param		X-Workspace-Id	header	int	true	"当前工作空间"
//	@Param		id				path	int	true	"Scene ID"
//	@Param		vid				path	int	true	"版本 ID"
//	@Success	204
//	@Failure	409	{object}	ErrorResponse
//	@Router		/api/admin/scenes/{id}/versions/{vid}/archive [post]
func (h *sceneHandler) archive(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	vid, ok := versionParam(c)
	if !ok {
		return
	}
	if err := h.uc.Archive(c.Request.Context(), id, vid); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}

// compare 版本对比
//
//	@Summary	版本对比
//	@Tags		admin-scene
//	@Produce	json
//	@Param		X-Workspace-Id	header		int	true	"当前工作空间"
//	@Param		id				path		int	true	"Scene ID"
//	@Param		a				query		int	true	"版本 ID A"
//	@Param		b				query		int	true	"版本 ID B"
//	@Success	200				{object}	VersionCompareResponse
//	@Router		/api/admin/scenes/{id}/versions/compare [get]
func (h *sceneHandler) compare(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	a, errA := strconv.ParseInt(c.Query("a"), 10, 64)
	b, errB := strconv.ParseInt(c.Query("b"), 10, 64)
	if errA != nil || errB != nil {
		fail(c, apperr.BadRequest("a、b 需为版本 ID"))
		return
	}
	va, vb, diffs, err := h.uc.Compare(c.Request.Context(), id, a, b)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, VersionCompareResponse{A: toVersionDTO(va), B: toVersionDTO(vb), Diffs: diffs})
}

// ExportScenesRequest 场景导出请求。
type ExportScenesRequest struct {
	IDs []int64 `json:"ids" binding:"required"`
}

// export 导出场景
//
//	@Summary	导出场景（含全部版本；模型以供应商协议类型、地址与上游模型标识表示）
//	@Tags		admin-scene
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int						true	"当前工作空间"
//	@Param		body			body		ExportScenesRequest		true	"场景 ID 列表"
//	@Success	200				{object}	admin.SceneTransferData
//	@Router		/api/admin/scenes/export [post]
func (h *sceneHandler) export(c *gin.Context) {
	var req ExportScenesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("ids 必填"))
		return
	}
	data, err := h.uc.Export(c.Request.Context(), req.IDs)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, data)
}

// importScenes 导入场景
//
//	@Summary	导入场景（编码已存在的忽略；找不到的模型返回 unresolved，指定 modelMappings 替代后重试）
//	@Tags		admin-scene
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int						true	"当前工作空间"
//	@Param		body			body		admin.SceneTransferData	true	"导出得到的场景包"
//	@Success	200				{object}	admin.SceneImportResult
//	@Failure	400				{object}	ErrorResponse
//	@Router		/api/admin/scenes/import [post]
func (h *sceneHandler) importScenes(c *gin.Context) {
	var req admin.SceneTransferData
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("导入内容不是合法的 JSON"))
		return
	}
	res, err := h.uc.Import(c.Request.Context(), &req)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, res)
}
