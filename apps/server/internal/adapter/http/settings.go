package http

import (
	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/admin"
)

// SettingDTO 单个系统设置。敏感参数的 value 已脱敏。
type SettingDTO struct {
	Key            string   `json:"key"`
	Group          string   `json:"group"`
	Label          string   `json:"label"`
	Kind           string   `json:"kind" enums:"int,bool,enum,string,secret"`
	Mode           string   `json:"mode" enums:"hot,restart,readonly"`
	Options        []string `json:"options"`
	Sensitive      bool     `json:"sensitive"`
	Value          string   `json:"value"`
	Default        string   `json:"default"`
	Source         string   `json:"source" enums:"default,dotenv,file,env"`
	Locked         bool     `json:"locked"`
	ReadOnly       bool     `json:"readOnly"`
	PendingRestart bool     `json:"pendingRestart"`
}

// SettingsResponse 系统设置列表。
type SettingsResponse struct {
	Items          []SettingDTO `json:"items"`
	PendingRestart []string     `json:"pendingRestart"`
	Notices        []string     `json:"notices"`
}

// UpdateSettingsRequest 批量修改设置，仅提交被修改的键，值统一为字符串。
type UpdateSettingsRequest struct {
	Values map[string]string `json:"values" binding:"required"`
}

func toSettingsResponse(r admin.SettingsResult) SettingsResponse {
	items := make([]SettingDTO, 0, len(r.Items))
	for _, v := range r.Items {
		opts := v.Options
		if opts == nil {
			opts = []string{}
		}
		items = append(items, SettingDTO{
			Key: v.Key, Group: v.Group, Label: v.Label, Kind: v.Kind, Mode: string(v.Mode), Options: opts,
			Sensitive: v.Sensitive, Value: v.Value, Default: v.Default, Source: v.Source,
			Locked: v.Locked, ReadOnly: v.ReadOnly, PendingRestart: v.PendingRestart,
		})
	}
	pr, nt := r.PendingRestart, r.Notices
	if pr == nil {
		pr = []string{}
	}
	if nt == nil {
		nt = []string{}
	}
	return SettingsResponse{Items: items, PendingRestart: pr, Notices: nt}
}

type settingsHandler struct{ uc *admin.SettingsUsecase }

// list 查询系统设置
//
//	@Summary	查询系统设置（敏感项脱敏）
//	@Tags		admin-settings
//	@Produce	json
//	@Success	200	{object}	SettingsResponse
//	@Failure	401	{object}	ErrorResponse
//	@Router		/api/admin/settings [get]
func (h *settingsHandler) list(c *gin.Context) {
	c.JSON(200, toSettingsResponse(h.uc.List()))
}

// update 修改系统设置
//
//	@Summary	批量修改系统设置，即时类参数立即生效，其余待重启
//	@Tags		admin-settings
//	@Accept		json
//	@Produce	json
//	@Param		body	body		UpdateSettingsRequest	true	"被修改的参数"
//	@Success	200		{object}	SettingsResponse
//	@Failure	400		{object}	ErrorResponse
//	@Failure	401		{object}	ErrorResponse
//	@Failure	409		{object}	ErrorResponse
//	@Failure	500		{object}	ErrorResponse
//	@Router		/api/admin/settings [put]
func (h *settingsHandler) update(c *gin.Context) {
	var req UpdateSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("请求体格式错误"))
		return
	}
	res, err := h.uc.Update(c.Request.Context(), req.Values)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toSettingsResponse(res))
}
