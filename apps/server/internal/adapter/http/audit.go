package http

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/admin"
)

// AuditLogDTO 审计记录。
type AuditLogDTO struct {
	ID          int64          `json:"id"`
	CreatedAt   time.Time      `json:"createdAt"`
	Operator    string         `json:"operator"`
	OperatorID  *int64         `json:"operatorId"`
	WorkspaceID *int64         `json:"workspaceId"`
	Source      string         `json:"source"` // http / mcp / sql_console / system
	IP          string         `json:"ip"`
	Action      string         `json:"action"`
	TargetType  string         `json:"targetType"`
	TargetID    string         `json:"targetId"`
	TargetName  string         `json:"targetName"`
	Success     bool           `json:"success"`
	Summary     string         `json:"summary"`
	Detail      map[string]any `json:"detail"`
}

// AuditLogPageDTO 分页结果。
type AuditLogPageDTO struct {
	Total    int64         `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"pageSize"`
	Items    []AuditLogDTO `json:"items"`
}

func toAuditDTO(l *domain.AuditLog) AuditLogDTO {
	detail := map[string]any{}
	if len(l.Detail) > 0 {
		_ = json.Unmarshal(l.Detail, &detail)
	}
	return AuditLogDTO{
		ID: l.ID, CreatedAt: l.CreatedAt, Operator: l.Operator, OperatorID: l.OperatorID, WorkspaceID: l.WorkspaceID,
		Source: l.Source, IP: l.IP, Action: l.Action, TargetType: l.TargetType, TargetID: l.TargetID, TargetName: l.TargetName,
		Success: l.Success, Summary: l.Summary, Detail: detail,
	}
}

type auditHandler struct{ uc *admin.AuditUsecase }

// list 审计日志列表
//
//	@Summary	审计日志列表（仅超级管理员）
//	@Tags		admin-audit
//	@Produce	json
//	@Param		operator	query		string	false	"操作人账号（精确）"
//	@Param		action		query		string	false	"动作码，精确或前缀（如 user 匹配 user.*）"
//	@Param		targetType	query		string	false	"对象类型"
//	@Param		source		query		string	false	"来源 http/mcp/sql_console/system"
//	@Param		success		query		bool	false	"结果"
//	@Param		from		query		string	false	"开始时间 RFC3339（含）"
//	@Param		to			query		string	false	"结束时间 RFC3339（含）"
//	@Param		keyword		query		string	false	"关键字，匹配摘要与对象名"
//	@Param		page		query		int		false	"页码，默认 1"
//	@Param		pageSize	query		int		false	"每页条数，默认 20，最大 200"
//	@Success	200			{object}	AuditLogPageDTO
//	@Failure	400			{object}	ErrorResponse
//	@Failure	403			{object}	ErrorResponse
//	@Router		/api/admin/audit-logs [get]
func (h *auditHandler) list(c *gin.Context) {
	from, err := optTime(c, "from")
	if err != nil {
		fail(c, err)
		return
	}
	to, err := optTime(c, "to")
	if err != nil {
		fail(c, err)
		return
	}
	f := domain.AuditFilter{
		Operator: strings.TrimSpace(c.Query("operator")), Action: strings.TrimSpace(c.Query("action")),
		TargetType: strings.TrimSpace(c.Query("targetType")), Source: strings.TrimSpace(c.Query("source")),
		Keyword: strings.TrimSpace(c.Query("keyword")),
	}
	if !from.IsZero() {
		f.From = &from
	}
	if !to.IsZero() {
		f.To = &to
	}
	switch c.Query("success") {
	case "true":
		v := true
		f.Success = &v
	case "false":
		v := false
		f.Success = &v
	case "":
	default:
		fail(c, apperr.BadRequest("success 需为 true 或 false"))
		return
	}
	page, size := optInt(c, "page"), optInt(c, "pageSize")
	items, total, err := h.uc.List(c.Request.Context(), f, page, size)
	if err != nil {
		fail(c, err)
		return
	}
	// 与用例保持一致的回显：默认页码与每页条数、上限
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	} else if size > 200 {
		size = 200
	}
	out := make([]AuditLogDTO, 0, len(items))
	for i := range items {
		out = append(out, toAuditDTO(&items[i]))
	}
	c.JSON(200, AuditLogPageDTO{Total: total, Page: page, PageSize: size, Items: out})
}

// get 审计日志详情
//
//	@Summary	审计日志详情（仅超级管理员）
//	@Tags		admin-audit
//	@Produce	json
//	@Param		id	path		int	true	"审计记录 ID"
//	@Success	200	{object}	AuditLogDTO
//	@Failure	403	{object}	ErrorResponse
//	@Failure	404	{object}	ErrorResponse
//	@Router		/api/admin/audit-logs/{id} [get]
func (h *auditHandler) get(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	l, err := h.uc.Get(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toAuditDTO(l))
}
