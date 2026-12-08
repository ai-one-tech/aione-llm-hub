package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/secret"
	"aione-llm-hub/server/internal/usecase/admin"
)

// akView 虚拟密钥输出：只含脱敏值。完整 Key 仅 api_key_create 返回一次。
type akView struct {
	ID             int64      `json:"id"`
	Name           string     `json:"name"`
	KeyMasked      string     `json:"keyMasked"`
	Status         string     `json:"status"`
	ExpireAt       *time.Time `json:"expireAt"`
	SceneWhitelist []string   `json:"sceneWhitelist"`
	LastUsedAt     *time.Time `json:"lastUsedAt"`
	CreatedBy      string     `json:"createdBy"`
	CreatedAt      time.Time  `json:"createdAt"`
}

// akCreated 创建结果：额外携带完整 Key。
type akCreated struct {
	akView
	Key string `json:"key"`
}

func akToView(k *domain.ApiKey) akView {
	wl := k.SceneWhitelist
	if wl == nil {
		wl = []string{}
	}
	return akView{
		ID: k.ID, Name: k.Name, KeyMasked: secret.Mask(k.Key, 5, 4), Status: k.Status, ExpireAt: k.ExpireAt,
		SceneWhitelist: wl, LastUsedAt: k.LastUsedAt, CreatedBy: k.CreatedBy, CreatedAt: k.CreatedAt,
	}
}

type akUpsertArgs struct {
	ID             int64      `json:"id"`
	Name           string     `json:"name"`
	ExpireAt       *time.Time `json:"expireAt"`
	SceneWhitelist []string   `json:"sceneWhitelist"`
}

func akUpsertProps(withID bool) map[string]any {
	p := map[string]any{
		"name":           strProp("密钥备注名称"),
		"expireAt":       strProp("过期时间，RFC3339（如 2026-12-31T23:59:59+08:00）；省略表示永不过期"),
		"sceneWhitelist": arrProp("可调用的场景编码白名单；省略或为空表示不限制", schema{"type": "string"}),
	}
	if withID {
		p["id"] = intProp("API Key ID")
	}
	return p
}

func apiKeyTools(d Deps) []Tool {
	idSchema := obj(map[string]any{"id": intProp("API Key ID")}, "id")
	type idArgs struct {
		ID int64 `json:"id"`
	}
	return []Tool{
		{
			Name: "api_key_list",
			Description: "分页列出当前工作空间的虚拟密钥（API Key）。仅返回脱敏值 keyMasked，不含完整 Key。" +
				"支持 keyword（按名称模糊匹配，不区分大小写）、status 过滤；pageSize 默认 50，最大 200。返回 total、page、pageSize 与 items。",
			InputSchema: obj(mergeProps(map[string]any{
				"keyword": strProp("按名称模糊匹配，可选"),
				"status":  enumProp("按状态过滤，可选", domain.StatusActive, domain.StatusDisabled),
			}, pageProps(50, 200))),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					pageArgs
					Keyword string `json:"keyword"`
					Status  string `json:"status"`
				}
				if len(bytes.TrimSpace(raw)) > 0 {
					if err := args(raw, &a); err != nil {
						return nil, err
					}
				}
				a.normalize(50, 200)
				items, err := d.ApiKey.List(ctx)
				if err != nil {
					return nil, err
				}
				kw := strings.TrimSpace(a.Keyword)
				matched := make([]akView, 0, len(items))
				for i := range items {
					k := &items[i]
					if a.Status != "" && k.Status != a.Status {
						continue
					}
					if !kwMatch(kw, k.Name) {
						continue
					}
					matched = append(matched, akToView(k))
				}
				return paginate(matched, a.Page, a.PageSize), nil
			},
		},
		{
			Name:        "api_key_get",
			Description: "查看虚拟密钥详情。仅返回脱敏值 keyMasked，完整 Key 只在创建时返回一次。",
			InputSchema: idSchema,
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a idArgs
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				k, err := d.ApiKey.Get(ctx, a.ID)
				if err != nil {
					return nil, err
				}
				return akToView(k), nil
			},
		},
		{
			Name: "api_key_create",
			Description: "创建虚拟密钥。完整 Key 仅在本次结果的 key 字段中返回一次，请立即保存 key，之后无法再次获取（api_key_get/list 只返回脱敏值）。" +
				"sceneWhitelist 中的场景编码必须存在于当前工作空间。",
			InputSchema: obj(akUpsertProps(false), "name"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a akUpsertArgs
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				k, err := d.ApiKey.Create(ctx, a.Name, a.ExpireAt, a.SceneWhitelist)
				if err != nil {
					return nil, err
				}
				return akCreated{akView: akToView(k), Key: k.Key}, nil
			},
		},
		{
			Name: "api_key_update",
			Description: "修改虚拟密钥的名称、过期时间与场景白名单（整体覆盖：省略 expireAt 表示取消过期，省略 sceneWhitelist 表示不限制场景）。" +
				"仅返回脱敏值，不改变 Key 本身。",
			InputSchema: obj(akUpsertProps(true), "id", "name"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a akUpsertArgs
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				k, err := d.ApiKey.Update(ctx, a.ID, a.Name, a.ExpireAt, a.SceneWhitelist)
				if err != nil {
					return nil, err
				}
				return akToView(k), nil
			},
		},
		{
			Name:        "api_key_set_status",
			Description: "启用或停用虚拟密钥（status: active / disabled）。停用即时生效：该密钥随后调用网关将鉴权失败。",
			InputSchema: obj(map[string]any{
				"id":     intProp("API Key ID"),
				"status": enumProp("目标状态", domain.StatusActive, domain.StatusDisabled),
			}, "id", "status"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					ID     int64  `json:"id"`
					Status string `json:"status"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if err := d.ApiKey.SetStatus(ctx, a.ID, a.Status); err != nil {
					return nil, err
				}
				return map[string]bool{"ok": true}, nil
			},
		},
		{
			Name:        "api_key_delete",
			Description: "删除虚拟密钥，不可恢复，使用该 Key 的调用方将立即鉴权失败。",
			InputSchema: idSchema,
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a idArgs
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if err := d.ApiKey.Delete(ctx, a.ID); err != nil {
					return nil, err
				}
				return map[string]bool{"ok": true}, nil
			},
		},
	}
}
