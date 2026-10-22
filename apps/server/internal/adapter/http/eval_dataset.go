package http

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/eval"
)

// EvalDatasetDTO 评测集响应。
type EvalDatasetDTO struct {
	ID          int64     `json:"id"`
	SceneID     int64     `json:"sceneId"`
	SceneCode   string    `json:"sceneCode"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	ItemCount   int64     `json:"itemCount"`
	CreatedBy   string    `json:"createdBy"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// EvalDatasetRequest 创建/修改评测集（修改时 sceneId 不可变）。
type EvalDatasetRequest struct {
	SceneID     int64  `json:"sceneId"`
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
}

// EvalItemDTO 评测集条目。
type EvalItemDTO struct {
	ID             int64          `json:"id"`
	Input          map[string]any `json:"input"`
	ExpectedOutput any            `json:"expectedOutput"`
	Tags           []string       `json:"tags"`
	SourceLogID    *int64         `json:"sourceLogId"`
	CreatedBy      string         `json:"createdBy"`
	CreatedAt      time.Time      `json:"createdAt"`
	UpdatedAt      time.Time      `json:"updatedAt"`
}

// EvalItemRequest 新增/修改条目。
type EvalItemRequest struct {
	Input          map[string]any `json:"input" binding:"required"`
	ExpectedOutput any            `json:"expectedOutput"`
	Tags           []string       `json:"tags"`
}

// EvalItemPageDTO 条目分页。
type EvalItemPageDTO struct {
	Total    int64         `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"pageSize"`
	Items    []EvalItemDTO `json:"items"`
}

// EvalFromLogsRequest 从调用日志创建条目。logIds 非空时按指定日志加入，忽略筛选条件。
type EvalFromLogsRequest struct {
	DryRun    bool       `json:"dryRun"` // 仅预览匹配数量
	LogIDs    []int64    `json:"logIds"`
	From      *time.Time `json:"from"`
	To        *time.Time `json:"to"`
	VersionID *int64     `json:"versionId"`
	ModelID   *int64     `json:"modelId"`
	Status    string     `json:"status"`
	APIKeyID  *int64     `json:"apiKeyId"`
	TraceID   string     `json:"traceId"`
	BizID     string     `json:"bizId"`
	Limit     int        `json:"limit"`
}

// EvalFromLogsResponse 创建/预览结果。
type EvalFromLogsResponse struct {
	Matched   int64 `json:"matched"`
	Added     int   `json:"added"`
	Skipped   int   `json:"skipped"`
	Truncated bool  `json:"truncated"`
}

// EvalImportResponse Excel 导入结果；errors 非空时整体未写入。
type EvalImportResponse struct {
	Added   int             `json:"added"`
	Skipped int             `json:"skipped"`
	Errors  []eval.RowError `json:"errors"`
}

func toEvalDatasetDTO(d *domain.EvalDataset) EvalDatasetDTO {
	return EvalDatasetDTO{
		ID: d.ID, SceneID: d.SceneID, SceneCode: d.SceneCode, Name: d.Name, Description: d.Description,
		ItemCount: d.ItemCount, CreatedBy: d.CreatedBy, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
}

func toEvalItemDTO(i *domain.EvalItem) EvalItemDTO {
	return EvalItemDTO{
		ID: i.ID, Input: i.Input, ExpectedOutput: i.ExpectedOutput, Tags: i.Tags, SourceLogID: i.SourceLogID,
		CreatedBy: i.CreatedBy, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt,
	}
}

type evalDatasetHandler struct{ uc *eval.DatasetUsecase }

func subID(c *gin.Context, name string) (int64, bool) {
	v, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || v <= 0 {
		fail(c, apperr.BadRequest(name+" 非法"))
		return 0, false
	}
	return v, true
}

func pageParams(c *gin.Context) (int, int) {
	page, size := optInt(c, "page"), optInt(c, "pageSize")
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	} else if size > 200 {
		size = 200
	}
	return page, size
}

// list 评测集列表
//
//	@Summary	评测集列表
//	@Tags		admin-eval-dataset
//	@Produce	json
//	@Param		X-Workspace-Id	header	int	true	"当前工作空间"
//	@Param		sceneId			query	int	false	"按 Scene 过滤"
//	@Success	200				{array}	EvalDatasetDTO
//	@Router		/api/admin/eval-datasets [get]
func (h *evalDatasetHandler) list(c *gin.Context) {
	sceneID, err := optInt64(c, "sceneId")
	if err != nil {
		fail(c, err)
		return
	}
	items, err := h.uc.List(c.Request.Context(), sceneID)
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]EvalDatasetDTO, 0, len(items))
	for i := range items {
		out = append(out, toEvalDatasetDTO(&items[i]))
	}
	c.JSON(200, out)
}

// get 评测集详情
//
//	@Summary	评测集详情
//	@Tags		admin-eval-dataset
//	@Produce	json
//	@Param		X-Workspace-Id	header		int	true	"当前工作空间"
//	@Param		id				path		int	true	"评测集 ID"
//	@Success	200				{object}	EvalDatasetDTO
//	@Router		/api/admin/eval-datasets/{id} [get]
func (h *evalDatasetHandler) get(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	d, err := h.uc.Get(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toEvalDatasetDTO(d))
}

// create 创建评测集
//
//	@Summary	创建评测集
//	@Tags		admin-eval-dataset
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int					true	"当前工作空间"
//	@Param		body			body		EvalDatasetRequest	true	"评测集"
//	@Success	201				{object}	EvalDatasetDTO
//	@Failure	409				{object}	ErrorResponse
//	@Router		/api/admin/eval-datasets [post]
func (h *evalDatasetHandler) create(c *gin.Context) {
	var req EvalDatasetRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.SceneID <= 0 {
		fail(c, apperr.BadRequest("name、sceneId 必填"))
		return
	}
	d, err := h.uc.Create(c.Request.Context(), req.SceneID, req.Name, req.Description)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, toEvalDatasetDTO(d))
}

// update 修改评测集
//
//	@Summary	修改评测集
//	@Tags		admin-eval-dataset
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int					true	"当前工作空间"
//	@Param		id				path		int					true	"评测集 ID"
//	@Param		body			body		EvalDatasetRequest	true	"评测集"
//	@Success	200				{object}	EvalDatasetDTO
//	@Router		/api/admin/eval-datasets/{id} [put]
func (h *evalDatasetHandler) update(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req EvalDatasetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("name 必填"))
		return
	}
	d, err := h.uc.Update(c.Request.Context(), id, req.Name, req.Description)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toEvalDatasetDTO(d))
}

// remove 删除评测集
//
//	@Summary	删除评测集（逻辑删除）
//	@Tags		admin-eval-dataset
//	@Param		X-Workspace-Id	header	int	true	"当前工作空间"
//	@Param		id				path	int	true	"评测集 ID"
//	@Success	204
//	@Router		/api/admin/eval-datasets/{id} [delete]
func (h *evalDatasetHandler) remove(c *gin.Context) {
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

// listItems 条目分页
//
//	@Summary	评测集条目列表
//	@Tags		admin-eval-dataset
//	@Produce	json
//	@Param		X-Workspace-Id	header		int	true	"当前工作空间"
//	@Param		id				path		int	true	"评测集 ID"
//	@Param		page			query		int	false	"页码，默认 1"
//	@Param		pageSize		query		int	false	"每页条数，默认 20，最大 200"
//	@Success	200				{object}	EvalItemPageDTO
//	@Router		/api/admin/eval-datasets/{id}/items [get]
func (h *evalDatasetHandler) listItems(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	page, size := pageParams(c)
	items, total, err := h.uc.ListItems(c.Request.Context(), id, page, size)
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]EvalItemDTO, 0, len(items))
	for i := range items {
		out = append(out, toEvalItemDTO(&items[i]))
	}
	c.JSON(200, EvalItemPageDTO{Total: total, Page: page, PageSize: size, Items: out})
}

// addItem 新增条目
//
//	@Summary	新增评测集条目
//	@Description	输入内容与已有条目相同时跳过（skipped=1）
//	@Tags		admin-eval-dataset
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int				true	"当前工作空间"
//	@Param		id				path		int				true	"评测集 ID"
//	@Param		body			body		EvalItemRequest	true	"条目"
//	@Success	201				{object}	EvalFromLogsResponse
//	@Router		/api/admin/eval-datasets/{id}/items [post]
func (h *evalDatasetHandler) addItem(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req EvalItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("input 必填"))
		return
	}
	r, err := h.uc.AddItem(c.Request.Context(), id, eval.ItemInput{Input: req.Input, ExpectedOutput: req.ExpectedOutput, Tags: req.Tags})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, EvalFromLogsResponse{Added: r.Added, Skipped: r.Skipped})
}

// updateItem 修改条目
//
//	@Summary	修改评测集条目
//	@Tags		admin-eval-dataset
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int				true	"当前工作空间"
//	@Param		id				path		int				true	"评测集 ID"
//	@Param		itemId			path		int				true	"条目 ID"
//	@Param		body			body		EvalItemRequest	true	"条目"
//	@Success	200				{object}	EvalItemDTO
//	@Failure	409				{object}	ErrorResponse
//	@Router		/api/admin/eval-datasets/{id}/items/{itemId} [put]
func (h *evalDatasetHandler) updateItem(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	itemID, ok := subID(c, "itemId")
	if !ok {
		return
	}
	var req EvalItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("input 必填"))
		return
	}
	it, err := h.uc.UpdateItem(c.Request.Context(), id, itemID, eval.ItemInput{Input: req.Input, ExpectedOutput: req.ExpectedOutput, Tags: req.Tags})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toEvalItemDTO(it))
}

// removeItem 删除条目
//
//	@Summary	删除评测集条目
//	@Tags		admin-eval-dataset
//	@Param		X-Workspace-Id	header	int	true	"当前工作空间"
//	@Param		id				path	int	true	"评测集 ID"
//	@Param		itemId			path	int	true	"条目 ID"
//	@Success	204
//	@Router		/api/admin/eval-datasets/{id}/items/{itemId} [delete]
func (h *evalDatasetHandler) removeItem(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	itemID, ok := subID(c, "itemId")
	if !ok {
		return
	}
	if err := h.uc.DeleteItem(c.Request.Context(), id, itemID); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}

// fromLogs 从调用日志创建条目
//
//	@Summary		从调用日志创建评测集条目
//	@Description	dryRun=true 仅返回匹配数量；logIds 非空时按指定日志加入（日志详情页一键加入）；否则按筛选条件取最新的 limit 条
//	@Tags			admin-eval-dataset
//	@Accept			json
//	@Produce		json
//	@Param			X-Workspace-Id	header		int					true	"当前工作空间"
//	@Param			id				path		int					true	"评测集 ID"
//	@Param			body			body		EvalFromLogsRequest	true	"筛选条件"
//	@Success		200				{object}	EvalFromLogsResponse
//	@Router			/api/admin/eval-datasets/{id}/items/from-logs [post]
func (h *evalDatasetHandler) fromLogs(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req EvalFromLogsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("请求体非法"))
		return
	}
	ctx := c.Request.Context()
	if len(req.LogIDs) > 0 {
		r, err := h.uc.AddFromLogIDs(ctx, id, req.LogIDs)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, EvalFromLogsResponse{Matched: int64(len(req.LogIDs)), Added: r.Added, Skipped: r.Skipped})
		return
	}
	f := eval.LogFilter{VersionID: req.VersionID, ModelID: req.ModelID, Status: req.Status, APIKeyID: req.APIKeyID, TraceID: req.TraceID, BizID: req.BizID, Limit: req.Limit}
	if req.From != nil {
		f.From = *req.From
	}
	if req.To != nil {
		f.To = *req.To
	}
	if req.DryRun {
		n, err := h.uc.PreviewFromLogs(ctx, id, f)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(200, EvalFromLogsResponse{Matched: n})
		return
	}
	r, err := h.uc.CreateFromLogs(ctx, id, f)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, EvalFromLogsResponse{Matched: int64(r.Matched), Added: r.Added, Skipped: r.Skipped, Truncated: r.Truncated})
}

// template 下载导入模板
//
//	@Summary	下载评测集 Excel 导入模板
//	@Tags		admin-eval-dataset
//	@Produce	application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
//	@Param		X-Workspace-Id	header	int	true	"当前工作空间"
//	@Param		id				path	int	true	"评测集 ID"
//	@Success	200				{file}	file
//	@Router		/api/admin/eval-datasets/{id}/template [get]
func (h *evalDatasetHandler) template(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	data, name, err := h.uc.Template(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
}

// importExcel 导入 Excel
//
//	@Summary		导入评测集条目（Excel）
//	@Description	任一行校验失败则整体不写入，返回 errors 报告
//	@Tags			admin-eval-dataset
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			X-Workspace-Id	header		int		true	"当前工作空间"
//	@Param			id				path		int		true	"评测集 ID"
//	@Param			file			formData	file	true	"xlsx 文件"
//	@Success		200				{object}	EvalImportResponse
//	@Router			/api/admin/eval-datasets/{id}/import [post]
func (h *evalDatasetHandler) importExcel(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 6<<20)
	fh, err := c.FormFile("file")
	if err != nil {
		fail(c, apperr.BadRequest("请上传 file 字段（xlsx，≤5MB）"))
		return
	}
	f, err := fh.Open()
	if err != nil {
		fail(c, apperr.BadRequest("读取文件失败"))
		return
	}
	defer f.Close()
	r, err := h.uc.Import(c.Request.Context(), id, f)
	if err != nil {
		fail(c, err)
		return
	}
	errs := r.Errors
	if errs == nil {
		errs = []eval.RowError{}
	}
	c.JSON(200, EvalImportResponse{Added: r.Added, Skipped: r.Skipped, Errors: errs})
}
