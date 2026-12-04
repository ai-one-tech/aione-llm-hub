package http

import (
	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/admin"
)

// SQLExecRequest 执行 SQL 请求。
type SQLExecRequest struct {
	SQL string `json:"sql" binding:"required"`
}

// SQLExecResponse 执行结果；无结果集的语句 columns/rows 为空。
type SQLExecResponse struct {
	Columns    []string    `json:"columns"`
	Rows       [][]*string `json:"rows"`
	Truncated  bool        `json:"truncated"`
	CommandTag string      `json:"commandTag"`
	Affected   int64       `json:"affected"`
	ElapsedMs  int64       `json:"elapsedMs"`
}

type sqlConsoleHandler struct{ uc *admin.SQLConsoleUsecase }

// exec 执行单条 SQL
//
//	@Summary	执行单条 SQL（仅超级管理员；事务内执行，成功提交、失败回滚）
//	@Tags		admin-sql-console
//	@Accept		json
//	@Produce	json
//	@Param		body	body		SQLExecRequest	true	"SQL"
//	@Success	200		{object}	SQLExecResponse
//	@Failure	400		{object}	ErrorResponse
//	@Failure	403		{object}	ErrorResponse
//	@Router		/api/admin/sql/exec [post]
func (h *sqlConsoleHandler) exec(c *gin.Context) {
	var req SQLExecRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("请求体格式错误"))
		return
	}
	res, err := h.uc.Exec(c.Request.Context(), req.SQL)
	if err != nil {
		fail(c, err)
		return
	}
	cols, rows := res.Columns, res.Rows
	if cols == nil {
		cols = []string{}
	}
	if rows == nil {
		rows = [][]*string{}
	}
	c.JSON(200, SQLExecResponse{Columns: cols, Rows: rows, Truncated: res.Truncated,
		CommandTag: res.CommandTag, Affected: res.Affected, ElapsedMs: res.ElapsedMS})
}
