package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/admin"
)

func hasCapability(caps []string, want string) bool {
	for _, c := range caps {
		if strings.EqualFold(c, want) {
			return true
		}
	}
	return false
}

// llmProviderView 供应商输出：凭证只写不读，仅暴露是否已配置。绝不能直接输出 domain.Provider。
type llmProviderView struct {
	ID                   int64     `json:"id"`
	Name                 string    `json:"name"`
	Type                 string    `json:"type"`
	BaseURL              string    `json:"baseUrl"`
	Status               string    `json:"status"`
	CredentialConfigured bool      `json:"credentialConfigured"`
	CreatedBy            string    `json:"createdBy"`
	CreatedAt            time.Time `json:"createdAt"`
	UpdatedAt            time.Time `json:"updatedAt"`
}

func llmToProvider(p *domain.Provider) llmProviderView {
	return llmProviderView{
		ID: p.ID, Name: p.Name, Type: p.Type, BaseURL: p.BaseURL, Status: p.Status,
		CredentialConfigured: p.Credential != "", CreatedBy: p.CreatedBy, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

// llmModelView 模型输出，字段命名与管理端 ModelDTO 一致。
type llmModelView struct {
	ID            int64          `json:"id"`
	ProviderID    int64          `json:"providerId"`
	Name          string         `json:"name"`
	ModelID       string         `json:"modelId"`
	TaskType      string         `json:"taskType"`
	ContextLength int32          `json:"contextLength"`
	Capabilities  []string       `json:"capabilities"`
	DefaultParams map[string]any `json:"defaultParams"`
	Pricing       domain.Pricing `json:"pricing"`
	Status        string         `json:"status"`
	CreatedBy     string         `json:"createdBy"`
	CreatedAt     time.Time      `json:"createdAt"`
	UpdatedAt     time.Time      `json:"updatedAt"`
}

func llmToModel(m *domain.Model) llmModelView {
	return llmModelView{
		ID: m.ID, ProviderID: m.ProviderID, Name: m.Name, ModelID: m.ModelID, TaskType: m.TaskType,
		ContextLength: m.ContextLength, Capabilities: m.Capabilities, DefaultParams: m.DefaultParams, Pricing: m.Pricing,
		Status: m.Status, CreatedBy: m.CreatedBy, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}

type llmIDArgs struct {
	ID int64 `json:"id"`
}

type llmStatusArgs struct {
	ID     int64  `json:"id"`
	Status string `json:"status"`
}

var llmOK = map[string]bool{"ok": true}

func llmPricingSchema() schema {
	num := func(d string) schema { return schema{"type": "number", "description": d} }
	nullNum := func(d string) schema { return schema{"type": []string{"number", "null"}, "description": d} }
	return schema{
		"type":        "object",
		"description": "单价（元 / 百万 token，0~1000000，最多 4 位小数）。cacheHit / cacheWrite 为 null 或省略表示同输入价",
		"properties": map[string]any{
			"input": num("输入单价"), "output": num("输出单价"),
			"cacheHit": nullNum("缓存命中单价"), "cacheWrite": nullNum("缓存创建单价"),
		},
		"additionalProperties": false,
	}
}

func llmStatusSchema(what string) schema {
	return obj(map[string]any{
		"id":     intProp(what + " ID"),
		"status": enumProp("目标状态", domain.StatusActive, domain.StatusDisabled),
	}, "id", "status")
}

func llmTools(d Deps) []Tool {
	idSchema := func(what string) schema { return obj(map[string]any{"id": intProp(what + " ID")}, "id") }
	return []Tool{
		{
			Name: "provider_list",
			Description: "列出模型供应商（平台级）。凭证只写不读，仅返回 credentialConfigured 表示是否已配置。" +
				"支持 keyword（匹配名称或 baseUrl，不区分大小写）、status、type 过滤。",
			InputSchema: obj(map[string]any{
				"keyword": strProp("按名称或 baseUrl 模糊匹配，可选"),
				"status":  enumProp("按状态过滤，可选", domain.StatusActive, domain.StatusDisabled),
				"type":    enumProp("按类型过滤，可选", domain.ProviderOpenAICompatible, domain.ProviderAnthropic),
			}),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					Keyword string `json:"keyword"`
					Status  string `json:"status"`
					Type    string `json:"type"`
				}
				if len(bytes.TrimSpace(raw)) > 0 {
					if err := args(raw, &a); err != nil {
						return nil, err
					}
				}
				items, err := d.Provider.ListProviders(ctx)
				if err != nil {
					return nil, err
				}
				kw := strings.TrimSpace(a.Keyword)
				out := make([]llmProviderView, 0, len(items))
				for i := range items {
					p := &items[i]
					if (a.Status != "" && p.Status != a.Status) || (a.Type != "" && p.Type != a.Type) {
						continue
					}
					if !kwMatch(kw, p.Name, p.BaseURL) {
						continue
					}
					out = append(out, llmToProvider(p))
				}
				return out, nil
			},
		},
		{
			Name:        "provider_get",
			Description: "查看供应商详情（不含凭证，仅返回 credentialConfigured）。",
			InputSchema: idSchema("供应商"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a llmIDArgs
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				p, err := d.Provider.GetProvider(ctx, a.ID)
				if err != nil {
					return nil, err
				}
				return llmToProvider(p), nil
			},
		},
		{
			Name: "provider_create",
			Description: "创建模型供应商。type 仅支持 openai_compatible / anthropic；baseUrl 需为 http(s) 地址。凭证（credential）只写不读，创建后无法再查看。" +
				"创建成功后会尽力向上游拉取一次模型清单并自动注册（失败不影响创建），可能产生延迟。",
			InputSchema: obj(map[string]any{
				"name":       strProp("供应商名称，唯一"),
				"type":       enumProp("供应商类型", domain.ProviderOpenAICompatible, domain.ProviderAnthropic),
				"baseUrl":    strProp("上游基础地址，http(s)"),
				"credential": strProp("上游凭证（API Key），只写不读"),
			}, "name", "type", "baseUrl"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					Name       string `json:"name"`
					Type       string `json:"type"`
					BaseURL    string `json:"baseUrl"`
					Credential string `json:"credential"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				p, err := d.Provider.CreateProvider(ctx, a.Name, a.Type, a.BaseURL, a.Credential)
				if err != nil {
					return nil, err
				}
				return llmToProvider(p), nil
			},
		},
		{
			Name: "provider_update",
			Description: "修改供应商名称、baseUrl 与凭证；type 不可修改。credential 留空或省略表示不修改凭证。" +
				"修改后会尽力向上游拉取一次模型清单并注册新模型，可能产生延迟。",
			InputSchema: obj(map[string]any{
				"id":         intProp("供应商 ID"),
				"name":       strProp("供应商名称"),
				"baseUrl":    strProp("上游基础地址，http(s)"),
				"credential": strProp("新的上游凭证；留空表示不修改"),
			}, "id", "name", "baseUrl"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					ID         int64  `json:"id"`
					Name       string `json:"name"`
					BaseURL    string `json:"baseUrl"`
					Credential string `json:"credential"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				p, err := d.Provider.UpdateProvider(ctx, a.ID, a.Name, a.BaseURL, a.Credential)
				if err != nil {
					return nil, err
				}
				return llmToProvider(p), nil
			},
		},
		{
			Name:        "provider_set_status",
			Description: "启用或停用供应商（status: active / disabled）。停用后其模型不再可用于新建与同步。",
			InputSchema: llmStatusSchema("供应商"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a llmStatusArgs
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if err := d.Provider.SetProviderStatus(ctx, a.ID, a.Status); err != nil {
					return nil, err
				}
				return llmOK, nil
			},
		},
		{
			Name:        "provider_delete",
			Description: "删除供应商，并连同其下全部模型一并删除，不可恢复。若其下模型仍被场景版本引用则拒绝删除（返回冲突错误），此时只能停用（provider_set_status）。",
			InputSchema: idSchema("供应商"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a llmIDArgs
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if err := d.Provider.DeleteProvider(ctx, a.ID); err != nil {
					return nil, err
				}
				return llmOK, nil
			},
		},
		{
			Name: "provider_sync_models",
			Description: "从供应商上游拉取模型清单并注册本地尚不存在的模型（已存在的不改动）。注意：会向上游发起真实请求，可能产生延迟甚至费用；" +
				"供应商需处于启用状态。返回 added（新增数）与 existing（已存在数）。",
			InputSchema: idSchema("供应商"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a llmIDArgs
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				r, err := d.Provider.SyncRemoteModels(ctx, a.ID)
				if err != nil {
					return nil, err
				}
				return map[string]int{"added": r.Added, "existing": r.Existing}, nil
			},
		},
		{
			Name: "model_list",
			Description: "分页列出模型，可通过 providerId 过滤到某个供应商。含单价 pricing 与默认调用参数 defaultParams。" +
				"支持 keyword（匹配模型显示名或上游标识 modelId，不区分大小写）、status、capability（需含该能力标签）过滤；" +
				"pageSize 默认 50，最大 200。返回 total、page、pageSize 与 items。",
			InputSchema: obj(mergeProps(map[string]any{
				"providerId": intProp("供应商 ID，可选"),
				"keyword":    strProp("按模型显示名或上游标识 modelId 模糊匹配，可选"),
				"status":     enumProp("按状态过滤，可选", domain.StatusActive, domain.StatusDisabled),
				"capability": strProp("按能力标签过滤，要求 capabilities 包含该值，可选"),
			}, pageProps(50, 200))),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					pageArgs
					ProviderID *int64 `json:"providerId"`
					Keyword    string `json:"keyword"`
					Status     string `json:"status"`
					Capability string `json:"capability"`
				}
				if len(bytes.TrimSpace(raw)) > 0 {
					if err := args(raw, &a); err != nil {
						return nil, err
					}
				}
				a.normalize(50, 200)
				items, err := d.Provider.ListModels(ctx, a.ProviderID)
				if err != nil {
					return nil, err
				}
				kw := strings.TrimSpace(a.Keyword)
				cap := strings.TrimSpace(a.Capability)
				matched := make([]llmModelView, 0, len(items))
				for i := range items {
					m := &items[i]
					if a.Status != "" && m.Status != a.Status {
						continue
					}
					if !kwMatch(kw, m.Name, m.ModelID) {
						continue
					}
					if cap != "" && !hasCapability(m.Capabilities, cap) {
						continue
					}
					matched = append(matched, llmToModel(m))
				}
				return paginate(matched, a.Page, a.PageSize), nil
			},
		},
		{
			Name:        "model_create",
			Description: "在指定供应商下注册模型（供应商需启用；同一供应商下 modelId 唯一）。defaultParams 为模型级默认调用参数，场景版本同名参数优先。",
			InputSchema: obj(map[string]any{
				"providerId":    intProp("供应商 ID（按工作空间隔离，须属于目标空间）"),
				"name":          strProp("模型显示名"),
				"modelId":       strProp("上游模型标识"),
				"contextLength": intProp("上下文长度（token），不能为负，默认 0"),
				"capabilities":  arrProp("能力标签", schema{"type": "string"}),
				"defaultParams": objProp("模型级默认调用参数，如 temperature、max_tokens"),
				"pricing":       llmPricingSchema(),
			}, "providerId", "name", "modelId"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					ProviderID    int64           `json:"providerId"`
					Name          string          `json:"name"`
					ModelID       string          `json:"modelId"`
					ContextLength int32           `json:"contextLength"`
					Capabilities  []string        `json:"capabilities"`
					DefaultParams map[string]any  `json:"defaultParams"`
					Pricing       *domain.Pricing `json:"pricing"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				m, err := d.Provider.CreateModel(ctx, a.ProviderID, a.Name, a.ModelID, a.ContextLength, a.Capabilities, a.DefaultParams, a.Pricing)
				if err != nil {
					return nil, err
				}
				return llmToModel(m), nil
			},
		},
		{
			Name: "model_update",
			Description: "修改模型（providerId 与 modelId 不可改）。name、contextLength、capabilities 为整体覆盖，省略即视为空值/0；" +
				"defaultParams 与 pricing 省略表示保持不变，defaultParams 传 {} 表示清空。",
			InputSchema: obj(map[string]any{
				"id":            intProp("模型 ID"),
				"name":          strProp("模型显示名"),
				"contextLength": intProp("上下文长度（token），不能为负"),
				"capabilities":  arrProp("能力标签", schema{"type": "string"}),
				"defaultParams": objProp("模型级默认调用参数；省略保持不变，{} 清空"),
				"pricing":       llmPricingSchema(),
			}, "id", "name"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					ID            int64           `json:"id"`
					Name          string          `json:"name"`
					ContextLength int32           `json:"contextLength"`
					Capabilities  []string        `json:"capabilities"`
					DefaultParams map[string]any  `json:"defaultParams"`
					Pricing       *domain.Pricing `json:"pricing"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				m, err := d.Provider.UpdateModel(ctx, a.ID, a.Name, a.ContextLength, a.Capabilities, a.DefaultParams, a.Pricing)
				if err != nil {
					return nil, err
				}
				return llmToModel(m), nil
			},
		},
		{
			Name:        "model_set_status",
			Description: "启用或停用模型（status: active / disabled）。停用会影响正在使用该模型的场景，请先确认。",
			InputSchema: llmStatusSchema("模型"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a llmStatusArgs
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if err := d.Provider.SetModelStatus(ctx, a.ID, a.Status); err != nil {
					return nil, err
				}
				return llmOK, nil
			},
		},
		{
			Name:        "model_delete",
			Description: "删除模型，不可恢复。模型已被场景版本引用时拒绝删除（返回冲突错误），只能停用（model_set_status）；该规则由系统保证。",
			InputSchema: idSchema("模型"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a llmIDArgs
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if err := d.Provider.DeleteModel(ctx, a.ID); err != nil {
					return nil, err
				}
				return llmOK, nil
			},
		},
		{
			Name: "model_test",
			Description: "测试模型连通性：向上游发送一条极短真实请求（\"hi\"，max_tokens=16），验证 baseUrl、凭证与模型标识。" +
				"注意：会产生真实的上游调用，可能产生少量费用与延迟（最长约 30 秒）。上游失败不视为工具错误，返回 ok=false 与 message。",
			InputSchema: idSchema("模型"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a llmIDArgs
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				r, err := d.Provider.TestModel(ctx, a.ID)
				if err != nil {
					return nil, err
				}
				return map[string]any{"ok": r.OK, "latencyMs": r.LatencyMs, "message": r.Message}, nil
			},
		},
	}
}
