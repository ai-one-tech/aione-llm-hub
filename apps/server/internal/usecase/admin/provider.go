package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

// ProviderUsecase 供应商与模型管理用例（平台级）。
type ProviderUsecase struct {
	providers port.ProviderRepository
	models    port.ModelRepository
	onChange  func() // 供应商/模型变更后用于使网关缓存失效，可为空
	lister    port.ModelLister
	factory   port.ProviderFactory
	rec       port.AuditRecorder
}

// WithAudit 注入审计记录器（用于导入汇总）。
func (u *ProviderUsecase) WithAudit(rec port.AuditRecorder) *ProviderUsecase {
	u.rec = rec
	return u
}

func NewProviderUsecase(p port.ProviderRepository, m port.ModelRepository, onChange func()) *ProviderUsecase {
	if onChange == nil {
		onChange = func() {}
	}
	return &ProviderUsecase{providers: p, models: m, onChange: onChange}
}

func mapRepoErr(err error, notFound, conflict string) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrNotFound):
		return apperr.NotFound(notFound)
	case errors.Is(err, domain.ErrConflict):
		return apperr.Conflict(conflict)
	}
	return apperr.Internal(err)
}

func validBaseURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// ---- 供应商 ----

func (u *ProviderUsecase) ListProviders(ctx context.Context) ([]domain.Provider, error) {
	items, err := u.providers.List(ctx)
	return items, mapRepoErr(err, "", "")
}

func (u *ProviderUsecase) GetProvider(ctx context.Context, id int64) (*domain.Provider, error) {
	p, err := u.providers.Get(ctx, id)
	return p, mapRepoErr(err, "供应商不存在", "")
}

// RevealCredential 返回供应商凭证明文，并记录一条审计（不含凭证内容）。
func (u *ProviderUsecase) RevealCredential(ctx context.Context, id int64) (*domain.Provider, error) {
	p, err := u.GetProvider(ctx, id)
	if err != nil {
		return nil, err
	}
	emitAudit(ctx, u.rec, audit.Entry{
		Action: audit.ActionProviderRevealCredential, TargetType: "provider", TargetID: idStr(id), TargetName: p.Name, WorkspaceID: wsFrom(ctx),
		Summary: "查看供应商 " + p.Name + " 的凭证明文",
	})
	return p, nil
}

func (u *ProviderUsecase) CreateProvider(ctx context.Context, name, typ, baseURL, credential string) (*domain.Provider, error) {
	name = strings.TrimSpace(name)
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if name == "" {
		return nil, apperr.BadRequest("name 不能为空")
	}
	if !domain.ValidProviderType(typ) {
		return nil, apperr.BadRequest("type 仅支持 openai_compatible / anthropic")
	}
	if !validBaseURL(baseURL) {
		return nil, apperr.BadRequest("baseUrl 需为 http(s) 地址")
	}
	p, err := u.providers.Create(ctx, &domain.Provider{
		Name: name, Type: typ, BaseURL: baseURL, Credential: credential, CreatedBy: reqctx.Operator(ctx),
	})
	if err != nil {
		return nil, mapRepoErr(err, "", "供应商名称已存在")
	}
	u.autoSyncModels(ctx, p, "创建")
	return p, nil
}

// autoSyncModels 供应商创建/更新后尽力加载一次远端模型；失败不影响主操作，用户可稍后手动重试。
func (u *ProviderUsecase) autoSyncModels(ctx context.Context, p *domain.Provider, action string) {
	if u.lister == nil || p == nil || p.Status != domain.StatusActive {
		return
	}
	res, err := u.SyncRemoteModels(ctx, p.ID)
	if err != nil {
		slog.Warn("供应商"+action+"后加载远端模型失败", "provider", p.Name, "err", err)
		return
	}
	slog.Info("供应商"+action+"后已加载远端模型", "provider", p.Name, "added", res.Added)
}

// UpdateProvider credential 为空表示保持原值。
func (u *ProviderUsecase) UpdateProvider(ctx context.Context, id int64, name, baseURL, credential string) (*domain.Provider, error) {
	name = strings.TrimSpace(name)
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if name == "" {
		return nil, apperr.BadRequest("name 不能为空")
	}
	if !validBaseURL(baseURL) {
		return nil, apperr.BadRequest("baseUrl 需为 http(s) 地址")
	}
	p, err := u.providers.Update(ctx, id, name, baseURL, credential)
	if err != nil {
		return p, mapRepoErr(err, "供应商不存在", "供应商名称已存在")
	}
	u.onChange()
	u.autoSyncModels(ctx, p, "更新")
	return p, nil
}

func (u *ProviderUsecase) SetProviderStatus(ctx context.Context, id int64, status string) error {
	if status != domain.StatusActive && status != domain.StatusDisabled {
		return apperr.BadRequest("status 仅支持 active / disabled")
	}
	err := u.providers.SetStatus(ctx, id, status)
	if err == nil {
		u.onChange()
	}
	return mapRepoErr(err, "供应商不存在", "")
}

// DeleteProvider 供应商下的模型被场景引用时拒绝删除，只能停用；否则连同模型一并删除。
func (u *ProviderUsecase) DeleteProvider(ctx context.Context, id int64) error {
	n, err := u.providers.CountSceneRefs(ctx, id)
	if err != nil {
		return apperr.Internal(err)
	}
	if n > 0 {
		return apperr.Conflict("供应商下的模型仍被场景引用，请先解除引用或改为停用")
	}
	err = u.providers.Delete(ctx, id)
	if err == nil {
		u.onChange()
	}
	return mapRepoErr(err, "供应商不存在", "")
}

// ---- 模型 ----

func (u *ProviderUsecase) ListModels(ctx context.Context, providerID *int64) ([]domain.Model, error) {
	items, err := u.models.List(ctx, providerID)
	return items, mapRepoErr(err, "", "")
}

func (u *ProviderUsecase) GetModel(ctx context.Context, id int64) (*domain.Model, error) {
	m, err := u.models.Get(ctx, id)
	return m, mapRepoErr(err, "模型不存在", "")
}

func (u *ProviderUsecase) CreateModel(ctx context.Context, providerID int64, name, modelID string, contextLength int32, capabilities []string, defaultParams map[string]any, pricing *domain.Pricing) (*domain.Model, error) {
	name, modelID = strings.TrimSpace(name), strings.TrimSpace(modelID)
	if name == "" || modelID == "" {
		return nil, apperr.BadRequest("name 与 modelId 不能为空")
	}
	if contextLength < 0 {
		return nil, apperr.BadRequest("contextLength 不能为负")
	}
	var pr domain.Pricing
	if pricing != nil {
		if !pricing.Valid() {
			return nil, errBadPricing
		}
		pr = *pricing
	}
	p, err := u.providers.Get(ctx, providerID)
	if err != nil {
		return nil, mapRepoErr(err, "供应商不存在", "")
	}
	if p.Status != domain.StatusActive {
		return nil, apperr.BadRequest("供应商已停用")
	}
	if capabilities == nil {
		capabilities = []string{}
	}
	m, err := u.models.Create(ctx, &domain.Model{
		ProviderID: providerID, Name: name, ModelID: modelID, TaskType: domain.TaskTypeChat,
		ContextLength: contextLength, Capabilities: capabilities, DefaultParams: defaultParams, Pricing: pr, CreatedBy: reqctx.Operator(ctx),
	})
	return m, mapRepoErr(err, "", "该供应商下已存在相同 modelId")
}

// SyncResult 远端模型同步结果。
type SyncResult struct {
	Added    int
	Existing int
}

// SetModelLister 注入上游模型拉取能力（未注入时同步功能不可用）。
func (u *ProviderUsecase) SetModelLister(l port.ModelLister) { u.lister = l }

// SetProviderFactory 注入上游调用能力（未注入时模型测试不可用）。
func (u *ProviderUsecase) SetProviderFactory(f port.ProviderFactory) { u.factory = f }

// TestResult 模型连通性测试结果。
type TestResult struct {
	OK        bool
	LatencyMs int64
	Message   string
}

// TestModel 向模型发送一条极短请求，验证供应商 baseUrl、凭证与模型标识是否可用。
// 上游失败不视为接口错误，而是以 OK=false 返回原因。
func (u *ProviderUsecase) TestModel(ctx context.Context, modelID int64) (*TestResult, error) {
	if u.factory == nil {
		return nil, apperr.BadRequest("未启用模型测试")
	}
	m, err := u.models.Get(ctx, modelID)
	if err != nil {
		return nil, mapRepoErr(err, "模型不存在", "")
	}
	p, err := u.providers.Get(ctx, m.ProviderID)
	if err != nil {
		return nil, mapRepoErr(err, "供应商不存在", "")
	}
	impl, err := u.factory.For(p.Type)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	start := time.Now()
	_, err = impl.Invoke(ctx, &port.UpstreamRequest{
		BaseURL:    p.BaseURL,
		Credential: p.Credential,
		Body: map[string]any{
			"model":      m.ModelID,
			"messages":   []map[string]any{{"role": "user", "content": "hi"}},
			"max_tokens": 16,
		},
		IdleTimeout: 30 * time.Second,
	})
	res := &TestResult{OK: err == nil, LatencyMs: time.Since(start).Milliseconds()}
	if err != nil {
		res.Message = err.Error()
	}
	return res, nil
}

// SyncRemoteModels 拉取供应商上游模型清单，并注册本地尚不存在的模型（已存在的不改动）。
func (u *ProviderUsecase) SyncRemoteModels(ctx context.Context, providerID int64) (*SyncResult, error) {
	if u.lister == nil {
		return nil, apperr.BadRequest("未启用远端模型加载")
	}
	p, err := u.providers.Get(ctx, providerID)
	if err != nil {
		return nil, mapRepoErr(err, "供应商不存在", "")
	}
	if p.Status != domain.StatusActive {
		return nil, apperr.BadRequest("供应商已停用")
	}
	remote, err := u.lister.ListModels(ctx, p.Type, p.BaseURL, p.Credential)
	if err != nil {
		return nil, apperr.New(502, "upstream_error", remoteListFailMsg(err)).Wrap(err)
	}
	local, err := u.models.List(ctx, &providerID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	have := make(map[string]bool, len(local))
	for _, m := range local {
		have[m.ModelID] = true
	}
	res := &SyncResult{}
	// 逐个模型的审计静默，结束后若有新增则写一条汇总
	mctx := reqctx.WithAuditMuted(ctx)
	defer func() {
		if res.Added == 0 {
			return
		}
		emitAudit(ctx, u.rec, audit.Entry{
			Action: audit.ActionProviderSyncModels, TargetType: "provider", TargetID: idStr(providerID), TargetName: p.Name, WorkspaceID: wsFrom(ctx),
			Summary: fmt.Sprintf("同步供应商 %s 的远端模型：新增 %d 个", p.Name, res.Added),
			Detail:  map[string]any{"added": res.Added, "existing": res.Existing},
		})
	}()
	for _, r := range remote {
		if have[r.ID] {
			res.Existing++
			continue
		}
		_, err := u.models.Create(mctx, &domain.Model{
			ProviderID: providerID, Name: r.Name, ModelID: r.ID, TaskType: domain.TaskTypeChat,
			Capabilities: []string{}, CreatedBy: reqctx.Operator(ctx),
		})
		switch {
		case err == nil:
			res.Added++
		case errors.Is(err, domain.ErrConflict): // 并发下已被注册
			res.Existing++
		default:
			return res, apperr.Internal(err)
		}
	}
	return res, nil
}

var errBadPricing = apperr.BadRequest("单价需为 0 ~ 1000000 的数字，最多 4 位小数")

// UpdateModel 修改模型；defaultParams / pricing 为 nil 表示不修改（保持原值），defaultParams 传空对象表示清空。
func (u *ProviderUsecase) UpdateModel(ctx context.Context, id int64, name string, contextLength int32, capabilities []string, defaultParams map[string]any, pricing *domain.Pricing) (*domain.Model, error) {
	name = strings.TrimSpace(name)
	if name == "" || contextLength < 0 {
		return nil, apperr.BadRequest("name 不能为空且 contextLength 不能为负")
	}
	if capabilities == nil {
		capabilities = []string{}
	}
	if pricing != nil && !pricing.Valid() {
		return nil, errBadPricing
	}
	if defaultParams == nil || pricing == nil {
		cur, err := u.models.Get(ctx, id)
		if err != nil {
			return nil, mapRepoErr(err, "模型不存在", "")
		}
		if defaultParams == nil {
			defaultParams = cur.DefaultParams
		}
		if pricing == nil {
			pricing = &cur.Pricing
		}
	}
	m, err := u.models.Update(ctx, id, name, contextLength, capabilities, defaultParams, *pricing)
	if err == nil {
		u.onChange()
	}
	return m, mapRepoErr(err, "模型不存在", "")
}

func (u *ProviderUsecase) SetModelStatus(ctx context.Context, id int64, status string) error {
	if status != domain.StatusActive && status != domain.StatusDisabled {
		return apperr.BadRequest("status 仅支持 active / disabled")
	}
	err := u.models.SetStatus(ctx, id, status)
	if err == nil {
		u.onChange()
	}
	return mapRepoErr(err, "模型不存在", "")
}

// SetModelsStatus 批量启停模型；停用前由调用方通过 ModelSceneUsage 提示影响。
func (u *ProviderUsecase) SetModelsStatus(ctx context.Context, ids []int64, status string) error {
	if status != domain.StatusActive && status != domain.StatusDisabled {
		return apperr.BadRequest("status 仅支持 active / disabled")
	}
	if len(ids) == 0 {
		return apperr.BadRequest("ids 不能为空")
	}
	err := u.models.SetStatusBatch(ctx, ids, status)
	if err == nil {
		u.onChange()
	}
	return mapRepoErr(err, "模型不存在", "")
}

// ModelSceneUsage 返回模型被场景当前生效版本（未归档）使用的情况。
func (u *ProviderUsecase) ModelSceneUsage(ctx context.Context, ids []int64) ([]domain.ModelSceneUsage, error) {
	if len(ids) == 0 {
		return []domain.ModelSceneUsage{}, nil
	}
	out, err := u.models.ActiveSceneUsage(ctx, ids)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return out, nil
}

// DeleteModel 被 Scene 版本引用的模型只能停用。
func (u *ProviderUsecase) DeleteModel(ctx context.Context, id int64) error {
	ref, err := u.models.IsReferenced(ctx, id)
	if err != nil {
		return apperr.Internal(err)
	}
	if ref {
		return apperr.Conflict("模型已被 Scene 版本引用，只能停用不能删除")
	}
	err = u.models.Delete(ctx, id)
	if err == nil {
		u.onChange()
	}
	return mapRepoErr(err, "模型不存在", "")
}

// remoteListFailMsg 将上游失败原因转为可操作的提示（管理员可见，不含响应体）。
func remoteListFailMsg(err error) string {
	var ue *port.UpstreamError
	if !errors.As(err, &ue) {
		return "加载远端模型失败，请检查 baseUrl 与凭证"
	}
	switch {
	case ue.Status == 401 || ue.Status == 403:
		return fmt.Sprintf("加载远端模型失败（上游 %d）：凭证无效或无权限", ue.Status)
	case ue.Status == 404 || ue.Status == 405:
		return fmt.Sprintf("加载远端模型失败（上游 %d）：该上游可能未提供模型列表接口，或 baseUrl 路径有误；可手动注册模型", ue.Status)
	case ue.Status != 0:
		return fmt.Sprintf("加载远端模型失败（上游 %d），请检查 baseUrl 与凭证", ue.Status)
	default:
		return "加载远端模型失败：无法连接上游，请检查 baseUrl 与网络"
	}
}
