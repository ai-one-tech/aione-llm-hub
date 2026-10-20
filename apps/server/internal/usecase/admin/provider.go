package admin

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

// ProviderUsecase 供应商与模型管理用例（平台级）。
type ProviderUsecase struct {
	providers port.ProviderRepository
	models    port.ModelRepository
	onChange  func() // 供应商/模型变更后用于使网关缓存失效，可为空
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
	return p, mapRepoErr(err, "", "供应商名称已存在")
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
	if err == nil {
		u.onChange()
	}
	return p, mapRepoErr(err, "供应商不存在", "供应商名称已存在")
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

// DeleteProvider 下面仍有模型时拒绝删除，只能停用。
func (u *ProviderUsecase) DeleteProvider(ctx context.Context, id int64) error {
	n, err := u.providers.CountModels(ctx, id)
	if err != nil {
		return apperr.Internal(err)
	}
	if n > 0 {
		return apperr.Conflict("供应商下仍有模型，请先删除模型或改为停用")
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

func (u *ProviderUsecase) CreateModel(ctx context.Context, providerID int64, name, modelID string, contextLength int32, capabilities []string) (*domain.Model, error) {
	name, modelID = strings.TrimSpace(name), strings.TrimSpace(modelID)
	if name == "" || modelID == "" {
		return nil, apperr.BadRequest("name 与 modelId 不能为空")
	}
	if contextLength < 0 {
		return nil, apperr.BadRequest("contextLength 不能为负")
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
		ContextLength: contextLength, Capabilities: capabilities, CreatedBy: reqctx.Operator(ctx),
	})
	return m, mapRepoErr(err, "", "该供应商下已存在相同 modelId")
}

func (u *ProviderUsecase) UpdateModel(ctx context.Context, id int64, name string, contextLength int32, capabilities []string) (*domain.Model, error) {
	name = strings.TrimSpace(name)
	if name == "" || contextLength < 0 {
		return nil, apperr.BadRequest("name 不能为空且 contextLength 不能为负")
	}
	if capabilities == nil {
		capabilities = []string{}
	}
	m, err := u.models.Update(ctx, id, name, contextLength, capabilities)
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
