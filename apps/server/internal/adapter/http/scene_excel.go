package http

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/admin"
)

const xlsxMime = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

func sendXlsx(c *gin.Context, name string, data []byte) {
	c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
	c.Data(http.StatusOK, xlsxMime, data)
}

// excelTemplate 下载场景导入模板
//
//	@Summary		下载场景 Excel 导入模板（实时生成）
//	@Description	第 1 行为各列填写说明，第 2 行为表头，第 3 行起为数据
//	@Tags			admin-scene
//	@Produce		application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
//	@Param			X-Workspace-Id	header	int	true	"当前工作空间"
//	@Success		200				{file}	file
//	@Router			/api/admin/scenes/excel-template [get]
func (h *sceneHandler) excelTemplate(c *gin.Context) {
	data, err := h.uc.ExcelTemplate()
	if err != nil {
		fail(c, err)
		return
	}
	sendXlsx(c, "scene-import-template.xlsx", data)
}

// exportExcel 导出场景（Excel，仅生效版本）
//
//	@Summary	导出场景为 Excel（仅当前生效版本，格式与导入模板一致）
//	@Tags		admin-scene
//	@Accept		json
//	@Produce	application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
//	@Param		X-Workspace-Id	header	int					true	"当前工作空间"
//	@Param		body			body	ExportScenesRequest	true	"场景 ID 列表"
//	@Success	200				{file}	file
//	@Router		/api/admin/scenes/export-excel [post]
func (h *sceneHandler) exportExcel(c *gin.Context) {
	var req ExportScenesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("ids 必填"))
		return
	}
	data, err := h.uc.ExportExcel(c.Request.Context(), req.IDs)
	if err != nil {
		fail(c, err)
		return
	}
	sendXlsx(c, "scenes-"+time.Now().Format("20060102")+".xlsx", data)
}

func (h *sceneHandler) excelImport(c *gin.Context, commit bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 6<<20)
	fh, err := c.FormFile("file")
	if err != nil {
		fail(c, apperr.BadRequest("请上传 file 字段（xlsx，≤5MB）"))
		return
	}
	var mappings []admin.ModelMapping
	if s := c.PostForm("mappings"); s != "" {
		if err := json.Unmarshal([]byte(s), &mappings); err != nil {
			fail(c, apperr.BadRequest("mappings 不是合法的 JSON"))
			return
		}
	}
	f, err := fh.Open()
	if err != nil {
		fail(c, apperr.BadRequest("读取文件失败"))
		return
	}
	defer f.Close()
	rep, err := h.uc.ImportExcel(c.Request.Context(), f, mappings, commit)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, rep)
}

// previewExcel 预检场景 Excel
//
//	@Summary		预检场景 Excel（不写入）
//	@Description	逐行校验并返回报告；mappings 为可选的替代模型（JSON 数组）
//	@Tags			admin-scene
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			X-Workspace-Id	header		int		true	"当前工作空间"
//	@Param			file			formData	file	true	"xlsx 文件"
//	@Param			mappings		formData	string	false	"替代模型映射 JSON"
//	@Success		200				{object}	admin.SceneExcelReport
//	@Router			/api/admin/scenes/import-excel/preview [post]
func (h *sceneHandler) previewExcel(c *gin.Context) { h.excelImport(c, false) }

// importExcel 导入场景 Excel
//
//	@Summary		导入场景 Excel
//	@Description	导入前重新预检同一文件；存在错误行或找不到的模型时不写入任何数据
//	@Tags			admin-scene
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			X-Workspace-Id	header		int		true	"当前工作空间"
//	@Param			file			formData	file	true	"xlsx 文件"
//	@Param			mappings		formData	string	false	"替代模型映射 JSON"
//	@Success		200				{object}	admin.SceneExcelReport
//	@Router			/api/admin/scenes/import-excel [post]
func (h *sceneHandler) importExcel(c *gin.Context) { h.excelImport(c, true) }
