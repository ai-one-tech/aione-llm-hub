package admin

import (
	"context"
	"fmt"
	"strings"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/pkg/reqctx"
)

const TransferVersion = 1

// TransferModel 导出/导入中的模型配置。
type TransferModel struct {
	Name          string          `json:"name"`
	ModelID       string          `json:"modelId"`
	ContextLength int32           `json:"contextLength"`
	Capabilities  []string        `json:"capabilities"`
	DefaultParams map[string]any  `json:"defaultParams,omitempty"`
	Pricing       *domain.Pricing `json:"pricing,omitempty"`
	Status        string          `json:"status"`
}

func (m TransferModel) priceOrZero() domain.Pricing {
	if m.Pricing == nil {
		return domain.Pricing{}
	}
	return *m.Pricing
}

// TransferProvider 导出/导入中的供应商配置（含明文凭证，请妥善保管）。
type TransferProvider struct {
	Name       string          `json:"name"`
	Type       string          `json:"type"`
	BaseURL    string          `json:"baseUrl"`
	Credential string          `json:"credential"`
	Status     string          `json:"status"`
	Models     []TransferModel `json:"models"`
}

// TransferData 供应商配置包。
type TransferData struct {
	Version   int                `json:"version"`
	Providers []TransferProvider `json:"providers"`
}

// ImportResult 导入结果。
type ImportResult struct {
	Providers int `json:"providers"`
	Models    int `json:"models"`
}

// ExportProviders 导出当前工作空间指定供应商的全部配置与模型启停状态。
func (u *ProviderUsecase) ExportProviders(ctx context.Context, ids []int64) (*TransferData, error) {
	if len(ids) == 0 {
		return nil, apperr.BadRequest("请选择要导出的供应商")
	}
	want := make(map[int64]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	ps, err := u.providers.List(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	ms, err := u.models.List(ctx, nil)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	byProvider := map[int64][]TransferModel{}
	for _, m := range ms {
		if !want[m.ProviderID] {
			continue
		}
		caps := m.Capabilities
		if caps == nil {
			caps = []string{}
		}
		byProvider[m.ProviderID] = append(byProvider[m.ProviderID], TransferModel{
			Name: m.Name, ModelID: m.ModelID, ContextLength: m.ContextLength, Capabilities: caps, DefaultParams: m.DefaultParams, Pricing: &m.Pricing, Status: m.Status,
		})
	}
	out := &TransferData{Version: TransferVersion, Providers: []TransferProvider{}}
	for _, p := range ps {
		if !want[p.ID] {
			continue
		}
		models := byProvider[p.ID]
		if models == nil {
			models = []TransferModel{}
		}
		out.Providers = append(out.Providers, TransferProvider{
			Name: p.Name, Type: p.Type, BaseURL: p.BaseURL, Credential: p.Credential, Status: p.Status, Models: models,
		})
	}
	return out, nil
}

// ImportProviders 导入配置包：同名供应商覆盖更新，同 modelId 的模型覆盖更新，其余新建；整体先校验再写入。
func (u *ProviderUsecase) ImportProviders(ctx context.Context, data *TransferData) (res *ImportResult, retErr error) {
	if data == nil || data.Version != TransferVersion || len(data.Providers) == 0 {
		return nil, apperr.BadRequest("导入内容格式不正确")
	}
	for i, p := range data.Providers {
		if strings.TrimSpace(p.Name) == "" || !domain.ValidProviderType(p.Type) || !validBaseURL(strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")) {
			return nil, apperr.BadRequest(fmt.Sprintf("第 %d 个供应商的 name / type / baseUrl 不合法", i+1))
		}
	}
	existing, err := u.providers.List(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	byName := make(map[string]domain.Provider, len(existing))
	for _, p := range existing {
		byName[p.Name] = p
	}

	res = &ImportResult{}
	// 逐个供应商/模型的审计静默，结束后写一条汇总（含失败中断的情况）
	ctx, orig := reqctx.WithAuditMuted(ctx), ctx
	defer func() {
		e := audit.Entry{
			Action: audit.ActionProviderTransfer, TargetType: "provider", TargetID: "batch",
			Summary: fmt.Sprintf("导入供应商配置：%d 个供应商，%d 个模型", res.Providers, res.Models),
			Detail:  map[string]any{"providers": res.Providers, "models": res.Models},
		}
		if retErr != nil {
			e.Failed, e.Summary = true, "导入供应商配置（失败，已导入 "+fmt.Sprintf("%d 个供应商，%d 个模型", res.Providers, res.Models)+"）"
			e.Detail["error"] = truncateText(retErr.Error(), 500)
		}
		emitAudit(orig, u.rec, e)
	}()
	for _, tp := range data.Providers {
		name := strings.TrimSpace(tp.Name)
		baseURL := strings.TrimRight(strings.TrimSpace(tp.BaseURL), "/")
		var p *domain.Provider
		if old, ok := byName[name]; ok {
			p, err = u.providers.Update(ctx, old.ID, name, baseURL, tp.Credential)
			if err != nil {
				return res, mapRepoErr(err, "供应商不存在", "供应商名称已存在")
			}
		} else {
			p, err = u.providers.Create(ctx, &domain.Provider{
				Name: name, Type: tp.Type, BaseURL: baseURL, Credential: tp.Credential, CreatedBy: reqctx.Operator(ctx),
			})
			if err != nil {
				return res, mapRepoErr(err, "", "供应商名称已存在")
			}
		}
		res.Providers++
		n, err := u.importModels(ctx, p.ID, tp.Models)
		res.Models += n
		if err != nil {
			return res, err
		}
		// 供应商状态最后设置：创建模型要求供应商处于启用状态
		status := tp.Status
		if status != domain.StatusDisabled {
			status = domain.StatusActive
		}
		if p.Status != status {
			if err := u.providers.SetStatus(ctx, p.ID, status); err != nil {
				return res, mapRepoErr(err, "供应商不存在", "")
			}
		}
	}
	u.onChange()
	return res, nil
}

func (u *ProviderUsecase) importModels(ctx context.Context, providerID int64, models []TransferModel) (int, error) {
	local, err := u.models.List(ctx, &providerID)
	if err != nil {
		return 0, apperr.Internal(err)
	}
	byModelID := make(map[string]domain.Model, len(local))
	for _, m := range local {
		byModelID[m.ModelID] = m
	}
	n := 0
	for _, tm := range models {
		name, modelID := strings.TrimSpace(tm.Name), strings.TrimSpace(tm.ModelID)
		if tm.Pricing != nil && !tm.Pricing.Valid() {
			return n, errBadPricing
		}
		if name == "" || modelID == "" || tm.ContextLength < 0 {
			return n, apperr.BadRequest("模型的 name / modelId / contextLength 不合法")
		}
		caps := tm.Capabilities
		if caps == nil {
			caps = []string{}
		}
		cur, ok := byModelID[modelID]
		var m *domain.Model
		if ok {
			dp := tm.DefaultParams
			if dp == nil { // 旧版导出文件无该字段：保持现有配置
				dp = cur.DefaultParams
			}
			pr := cur.Pricing // 旧版导出文件无该字段：保持现有单价
			if tm.Pricing != nil {
				pr = *tm.Pricing
			}
			m, err = u.models.Update(ctx, cur.ID, name, tm.ContextLength, caps, dp, pr)
		} else {
			m, err = u.models.Create(ctx, &domain.Model{
				ProviderID: providerID, Name: name, ModelID: modelID, TaskType: domain.TaskTypeChat,
				ContextLength: tm.ContextLength, Capabilities: caps, DefaultParams: tm.DefaultParams, Pricing: tm.priceOrZero(), CreatedBy: reqctx.Operator(ctx),
			})
		}
		if err != nil {
			return n, mapRepoErr(err, "模型不存在", "该供应商下已存在相同 modelId")
		}
		status := tm.Status
		if status != domain.StatusDisabled {
			status = domain.StatusActive
		}
		if m.Status != status {
			if err := u.models.SetStatus(ctx, m.ID, status); err != nil {
				return n, mapRepoErr(err, "模型不存在", "")
			}
		}
		n++
	}
	return n, nil
}
