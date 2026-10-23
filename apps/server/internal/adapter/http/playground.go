package http

import (
	"encoding/json"
	"time"

	"github.com/gin-gonic/gin"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/admin"
)

// PlaygroundSessionDTO 场景测试会话。只含 apiKeyId，不含明文 Key。
type PlaygroundSessionDTO struct {
	ID        int64          `json:"id"`
	Title     string         `json:"title"`
	ApiKeyID  int64          `json:"apiKeyId"`
	SceneCode string         `json:"sceneCode"`
	InputMode string         `json:"inputMode"`
	Options   map[string]any `json:"options"`
	CreatedAt time.Time      `json:"createdAt"`
	UpdatedAt time.Time      `json:"updatedAt"`
}

// PlaygroundMessageDTO 会话消息。
type PlaygroundMessageDTO struct {
	ID               int64           `json:"id"`
	Role             string          `json:"role"`
	Content          string          `json:"content"`
	Status           string          `json:"status"`
	ErrorMsg         string          `json:"errorMsg"`
	TraceID          string          `json:"traceId"`
	BizID            string          `json:"bizId"`
	LatencyMs        int64           `json:"latencyMs"`
	FirstTokenMs     int64           `json:"firstTokenMs"`
	PromptTokens     int32           `json:"promptTokens"`
	CompletionTokens int32           `json:"completionTokens"`
	Debug            json.RawMessage `json:"debug" swaggertype:"object"`
	RawResponse      string          `json:"rawResponse"`
	CreatedAt        time.Time       `json:"createdAt"`
}

// PlaygroundSessionDetailDTO 会话详情（含消息）。
type PlaygroundSessionDetailDTO struct {
	PlaygroundSessionDTO
	Messages []PlaygroundMessageDTO `json:"messages"`
}

// PlaygroundSessionPage 会话分页。
type PlaygroundSessionPage struct {
	Total    int64                  `json:"total"`
	Page     int                    `json:"page"`
	PageSize int                    `json:"pageSize"`
	Items    []PlaygroundSessionDTO `json:"items"`
}

// PlaygroundSessionRequest 新建会话。
type PlaygroundSessionRequest struct {
	Title     string         `json:"title" binding:"required"`
	ApiKeyID  int64          `json:"apiKeyId"`
	SceneCode string         `json:"sceneCode"`
	InputMode string         `json:"inputMode"`
	Options   map[string]any `json:"options"`
}

// PlaygroundRenameRequest 重命名会话。
type PlaygroundRenameRequest struct {
	Title string `json:"title" binding:"required"`
}

// PlaygroundMessageInput 待追加的消息。
type PlaygroundMessageInput struct {
	Role             string          `json:"role" binding:"required"`
	Content          string          `json:"content"`
	Status           string          `json:"status"`
	ErrorMsg         string          `json:"errorMsg"`
	TraceID          string          `json:"traceId"`
	BizID            string          `json:"bizId"`
	LatencyMs        int64           `json:"latencyMs"`
	FirstTokenMs     int64           `json:"firstTokenMs"`
	PromptTokens     int32           `json:"promptTokens"`
	CompletionTokens int32           `json:"completionTokens"`
	Debug            json.RawMessage `json:"debug" swaggertype:"object"`
	RawResponse      string          `json:"rawResponse"`
}

// PlaygroundAppendRequest 追加消息，并同步会话当前的 Key/场景/模式/选项。
type PlaygroundAppendRequest struct {
	ApiKeyID  int64                    `json:"apiKeyId"`
	SceneCode string                   `json:"sceneCode"`
	InputMode string                   `json:"inputMode"`
	Options   map[string]any           `json:"options"`
	Messages  []PlaygroundMessageInput `json:"messages" binding:"required"`
}

func toPlaygroundSessionDTO(s *domain.PlaygroundSession) PlaygroundSessionDTO {
	return PlaygroundSessionDTO{ID: s.ID, Title: s.Title, ApiKeyID: s.ApiKeyID, SceneCode: s.SceneCode, InputMode: s.InputMode,
		Options: s.Options, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt}
}

func toPlaygroundMessageDTOs(ms []domain.PlaygroundMessage) []PlaygroundMessageDTO {
	out := make([]PlaygroundMessageDTO, 0, len(ms))
	for _, m := range ms {
		out = append(out, PlaygroundMessageDTO{ID: m.ID, Role: m.Role, Content: m.Content, Status: m.Status, ErrorMsg: m.ErrorMsg,
			TraceID: m.TraceID, BizID: m.BizID, LatencyMs: m.LatencyMS, FirstTokenMs: m.FirstTokenMS,
			PromptTokens: m.PromptTokens, CompletionTokens: m.CompletionTokens, Debug: m.Debug, RawResponse: m.RawResponse, CreatedAt: m.CreatedAt})
	}
	return out
}

type playgroundHandler struct{ uc *admin.PlaygroundUsecase }

// list 我的测试会话
//
//	@Summary	我的场景测试会话（仅当前操作人）
//	@Tags		admin-playground
//	@Produce	json
//	@Param		X-Workspace-Id	header		int	true	"当前工作空间"
//	@Param		page			query		int	false	"页码，默认 1"
//	@Param		pageSize		query		int	false	"每页条数，默认 30，最大 100"
//	@Success	200				{object}	PlaygroundSessionPage
//	@Router		/api/admin/playground/sessions [get]
func (h *playgroundHandler) list(c *gin.Context) {
	page, size := optInt(c, "page"), optInt(c, "pageSize")
	items, total, err := h.uc.List(c.Request.Context(), page, size)
	if err != nil {
		fail(c, err)
		return
	}
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 30
	}
	if size > 100 {
		size = 100
	}
	out := make([]PlaygroundSessionDTO, 0, len(items))
	for i := range items {
		out = append(out, toPlaygroundSessionDTO(&items[i]))
	}
	c.JSON(200, PlaygroundSessionPage{Total: total, Page: page, PageSize: size, Items: out})
}

// get 会话详情
//
//	@Summary	会话详情（含消息）；非本人会话返回 404
//	@Tags		admin-playground
//	@Produce	json
//	@Param		X-Workspace-Id	header		int	true	"当前工作空间"
//	@Param		id				path		int	true	"会话 ID"
//	@Success	200				{object}	PlaygroundSessionDetailDTO
//	@Router		/api/admin/playground/sessions/{id} [get]
func (h *playgroundHandler) get(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	s, msgs, err := h.uc.Get(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, PlaygroundSessionDetailDTO{PlaygroundSessionDTO: toPlaygroundSessionDTO(s), Messages: toPlaygroundMessageDTOs(msgs)})
}

// create 新建会话
//
//	@Summary	新建场景测试会话
//	@Tags		admin-playground
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int						true	"当前工作空间"
//	@Param		body			body		PlaygroundSessionRequest	true	"会话"
//	@Success	201				{object}	PlaygroundSessionDTO
//	@Router		/api/admin/playground/sessions [post]
func (h *playgroundHandler) create(c *gin.Context) {
	var req PlaygroundSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("title 必填"))
		return
	}
	s, err := h.uc.Create(c.Request.Context(), admin.SessionInput{Title: req.Title, ApiKeyID: req.ApiKeyID, SceneCode: req.SceneCode, InputMode: req.InputMode, Options: req.Options})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, toPlaygroundSessionDTO(s))
}

// rename 重命名会话
//
//	@Summary	重命名会话
//	@Tags		admin-playground
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int						true	"当前工作空间"
//	@Param		id				path		int						true	"会话 ID"
//	@Param		body			body		PlaygroundRenameRequest	true	"标题"
//	@Success	200				{object}	PlaygroundSessionDTO
//	@Router		/api/admin/playground/sessions/{id} [put]
func (h *playgroundHandler) rename(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req PlaygroundRenameRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("title 必填"))
		return
	}
	s, err := h.uc.Rename(c.Request.Context(), id, req.Title)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, toPlaygroundSessionDTO(s))
}

// remove 删除会话
//
//	@Summary	删除会话（连同消息不再可见）
//	@Tags		admin-playground
//	@Param		X-Workspace-Id	header	int	true	"当前工作空间"
//	@Param		id				path	int	true	"会话 ID"
//	@Success	204
//	@Router		/api/admin/playground/sessions/{id} [delete]
func (h *playgroundHandler) remove(c *gin.Context) {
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

// append 追加消息
//
//	@Summary	追加消息并同步会话的 Key/场景/模式/选项
//	@Tags		admin-playground
//	@Accept		json
//	@Produce	json
//	@Param		X-Workspace-Id	header		int						true	"当前工作空间"
//	@Param		id				path		int						true	"会话 ID"
//	@Param		body			body		PlaygroundAppendRequest	true	"消息"
//	@Success	200				{object}	PlaygroundSessionDetailDTO
//	@Router		/api/admin/playground/sessions/{id}/messages [post]
func (h *playgroundHandler) append(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req PlaygroundAppendRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, apperr.BadRequest("messages 必填"))
		return
	}
	msgs := make([]domain.PlaygroundMessage, 0, len(req.Messages))
	for _, m := range req.Messages {
		dbg := m.Debug
		if len(dbg) == 0 || string(dbg) == "null" {
			dbg = nil
		}
		msgs = append(msgs, domain.PlaygroundMessage{Role: m.Role, Content: m.Content, Status: m.Status, ErrorMsg: m.ErrorMsg,
			TraceID: m.TraceID, BizID: m.BizID, LatencyMS: m.LatencyMs, FirstTokenMS: m.FirstTokenMs,
			PromptTokens: m.PromptTokens, CompletionTokens: m.CompletionTokens, Debug: dbg, RawResponse: m.RawResponse})
	}
	s, saved, err := h.uc.Append(c.Request.Context(), id, admin.SessionInput{ApiKeyID: req.ApiKeyID, SceneCode: req.SceneCode, InputMode: req.InputMode, Options: req.Options}, msgs)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, PlaygroundSessionDetailDTO{PlaygroundSessionDTO: toPlaygroundSessionDTO(s), Messages: toPlaygroundMessageDTOs(saved)})
}
