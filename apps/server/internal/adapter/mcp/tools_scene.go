package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/admin"
)

// 输出结构与管理端 DTO 字段命名保持一致（lowerCamel）。
type sceneOut struct {
	ID                    int64      `json:"id"`
	SceneCode             string     `json:"sceneCode"`
	Name                  string     `json:"name"`
	Description           string     `json:"description"`
	TaskType              string     `json:"taskType"`
	Status                string     `json:"status"`
	ActiveVersionID       *int64     `json:"activeVersionId"`
	ActiveVersionNo       *int32     `json:"activeVersionNo,omitempty"`
	ActiveModelID         *int64     `json:"activeModelId,omitempty"`
	ActiveFallbackModelID *int64     `json:"activeFallbackModelId,omitempty"`
	ActivatedBy           string     `json:"activatedBy"`
	ActivatedAt           *time.Time `json:"activatedAt"`
	CreatedBy             string     `json:"createdBy"`
	CreatedAt             time.Time  `json:"createdAt"`
	UpdatedAt             time.Time  `json:"updatedAt"`
}

func toSceneOut(s *domain.Scene) sceneOut {
	return sceneOut{
		ID: s.ID, SceneCode: s.Code, Name: s.Name, Description: s.Description, TaskType: s.TaskType, Status: s.Status,
		ActiveVersionID: s.ActiveVersionID, ActiveVersionNo: s.ActiveVersionNo, ActiveModelID: s.ActiveModelID,
		ActiveFallbackModelID: s.ActiveFallbackModelID, ActivatedBy: s.ActivatedBy, ActivatedAt: s.ActivatedAt,
		CreatedBy: s.CreatedBy, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}

// sceneBrief 是 scene_list 的摘要输出，省略描述、创建/生效人与时间等字段以控制体积；完整信息见 scene_get。
type sceneBrief struct {
	ID                    int64  `json:"id"`
	SceneCode             string `json:"sceneCode"`
	Name                  string `json:"name"`
	TaskType              string `json:"taskType"`
	Status                string `json:"status"`
	ActiveVersionID       *int64 `json:"activeVersionId"`
	ActiveVersionNo       *int32 `json:"activeVersionNo,omitempty"`
	ActiveModelID         *int64 `json:"activeModelId,omitempty"`
	ActiveFallbackModelID *int64 `json:"activeFallbackModelId,omitempty"`
}

func toSceneBrief(s *domain.Scene) sceneBrief {
	return sceneBrief{
		ID: s.ID, SceneCode: s.Code, Name: s.Name, TaskType: s.TaskType, Status: s.Status,
		ActiveVersionID: s.ActiveVersionID, ActiveVersionNo: s.ActiveVersionNo,
		ActiveModelID: s.ActiveModelID, ActiveFallbackModelID: s.ActiveFallbackModelID,
	}
}

type versionOut struct {
	ID              int64                  `json:"id"`
	SceneID         int64                  `json:"sceneId"`
	VersionNo       int32                  `json:"versionNo"`
	PromptTemplate  []domain.PromptMessage `json:"promptTemplate"`
	VariableDefs    []domain.VariableDef   `json:"variableDefs"`
	Params          map[string]any         `json:"params"`
	ModelID         int64                  `json:"modelId"`
	FallbackModelID *int64                 `json:"fallbackModelId"`
	TimeoutMs       int32                  `json:"timeoutMs"`
	RetryTimes      int32                  `json:"retryTimes"`
	Status          string                 `json:"status"`
	Remark          string                 `json:"remark"`
	CreatedBy       string                 `json:"createdBy"`
	CreatedAt       time.Time              `json:"createdAt"`
	ChangedFields   []string               `json:"changedFields,omitempty"`
}

func toVersionOut(v *domain.SceneVersion) versionOut {
	return versionOut{
		ID: v.ID, SceneID: v.SceneID, VersionNo: v.VersionNo, PromptTemplate: v.Messages, VariableDefs: v.Variables,
		Params: v.Params, ModelID: v.ModelID, FallbackModelID: v.FallbackModelID, TimeoutMs: v.TimeoutMS,
		RetryTimes: v.RetryTimes, Status: v.Status, Remark: v.Remark, CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt,
	}
}

type activationOut struct {
	ID            int64     `json:"id"`
	FromVersionID *int64    `json:"fromVersionId"`
	ToVersionID   int64     `json:"toVersionId"`
	Operator      string    `json:"operator"`
	CreatedAt     time.Time `json:"createdAt"`
}

// versionArgs 版本配置参数（创建与修改共用，字段与管理端 SceneVersionRequest 一致）。
type versionArgs struct {
	SceneID                 int64                  `json:"sceneId"`
	VersionID               int64                  `json:"versionId"`
	PromptTemplate          []domain.PromptMessage `json:"promptTemplate"`
	VariableDefs            []domain.VariableDef   `json:"variableDefs"`
	Params                  map[string]any         `json:"params"`
	ModelID                 int64                  `json:"modelId"`
	FallbackModelID         *int64                 `json:"fallbackModelId"`
	TimeoutMs               int32                  `json:"timeoutMs"`
	RetryTimes              int32                  `json:"retryTimes"`
	Remark                  string                 `json:"remark"`
	ExpectedLatestVersionID *int64                 `json:"expectedLatestVersionId"`
}

func (a versionArgs) input() admin.VersionInput {
	return admin.VersionInput{
		Messages: a.PromptTemplate, Variables: a.VariableDefs, Params: a.Params, ModelID: a.ModelID,
		FallbackModelID: a.FallbackModelID, TimeoutMS: a.TimeoutMs, RetryTimes: a.RetryTimes, Remark: a.Remark,
		ExpectLatestVersionID: a.ExpectedLatestVersionID,
	}
}

func needID(v int64, name string) error {
	if v <= 0 {
		return apperr.BadRequest(name + " 必填，且为正整数")
	}
	return nil
}

type toolHandler = func(ctx context.Context, p *admin.McpPrincipal, raw json.RawMessage) (any, error)

// withScene 解码参数并校验 sceneId（以及可选的 versionId）后交给 fn。
func withScene[T any](needVersion bool, idsOf func(*T) (int64, int64), fn func(ctx context.Context, a T) (any, error)) toolHandler {
	return func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
		var a T
		if err := args(raw, &a); err != nil {
			return nil, err
		}
		sid, vid := idsOf(&a)
		if err := needID(sid, "sceneId"); err != nil {
			return nil, err
		}
		if needVersion {
			if err := needID(vid, "versionId"); err != nil {
				return nil, err
			}
		}
		return fn(ctx, a)
	}
}

type sceneRef struct {
	SceneID   int64 `json:"sceneId"`
	VersionID int64 `json:"versionId"`
}

func refIDs(a *sceneRef) (int64, int64) { return a.SceneID, a.VersionID }

var (
	sceneIDProp   = intProp("场景 ID（scene_list 返回的 id）")
	versionIDProp = intProp("版本 ID（scene_version_list 返回的 id，不是版本号）")

	versionProps = map[string]any{
		"sceneId":                 sceneIDProp,
		"promptTemplate":          arrProp("提示词模板消息列表，推理场景（chat）必填，嵌入场景忽略。content 可含 {{变量名}} 占位符", obj(map[string]any{"role": enumProp("消息角色", "system", "user", "assistant"), "content": strProp("消息内容")}, "role", "content")),
		"variableDefs":            arrProp("变量定义；模板中使用的变量必须在此声明", obj(map[string]any{"name": strProp("变量名"), "required": boolProp("是否必填"), "default": strProp("默认值"), "description": strProp("说明")}, "name")),
		"params":                  objProp("模型调用参数，如 temperature、max_tokens；与模型默认参数同名时以此为准"),
		"modelId":                 intProp("主模型 ID，必须存在且已启用。模型 ID 按工作空间隔离，须是目标空间（workspaceId）内的模型，可用 model_list 并传同一 workspaceId 查询"),
		"fallbackModelId":         intProp("降级模型 ID，不能与主模型相同，且须属于目标空间；不需要降级则不传"),
		"timeoutMs":               intProp("单次调用超时（毫秒），不传或 <=0 取 60000"),
		"retryTimes":              intProp("重试次数，0~5"),
		"remark":                  strProp("版本备注"),
		"expectedLatestVersionId": intProp("乐观锁：你所见的最新版本 ID（尚无版本传 0），与实际不一致则拒绝，避免并发覆盖；不传则不校验"),
	}
)

func versionSchema(withVersionID bool) schema {
	props := make(map[string]any, len(versionProps)+1)
	for k, v := range versionProps {
		props[k] = v
	}
	req := []string{"sceneId", "modelId"}
	if withVersionID {
		props["versionId"] = versionIDProp
		req = []string{"sceneId", "versionId", "modelId"}
	}
	return obj(props, req...)
}

func sceneTools(d Deps) []Tool {
	uc := d.Scene
	return []Tool{
		{
			Name: "scene_list",
			Description: "分页列出当前工作空间的场景摘要（id、sceneCode、name、taskType、status、生效版本号 activeVersionNo、生效模型 activeModelId、降级模型 activeFallbackModelId）。" +
				"支持 keyword（匹配编码或名称，不区分大小写）、status、taskType 过滤；pageSize 默认 50，最大 200。返回 total、page、pageSize 与 items。完整详情（描述、创建人、时间等）请用 scene_get。",
			InputSchema: obj(mergeProps(map[string]any{
				"keyword":  strProp("按场景编码或名称模糊匹配，可选"),
				"status":   strProp("按场景状态精确过滤，可选"),
				"taskType": enumProp("按场景类型过滤，可选", "chat", "embedding"),
			}, pageProps(50, 200))),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					pageArgs
					Keyword  string `json:"keyword"`
					Status   string `json:"status"`
					TaskType string `json:"taskType"`
				}
				if len(bytes.TrimSpace(raw)) > 0 {
					if err := args(raw, &a); err != nil {
						return nil, err
					}
				}
				a.normalize(50, 200)
				items, err := uc.List(ctx)
				if err != nil {
					return nil, err
				}
				kw := strings.TrimSpace(a.Keyword)
				matched := make([]sceneBrief, 0, len(items))
				for i := range items {
					s := &items[i]
					if (a.Status != "" && s.Status != a.Status) || (a.TaskType != "" && s.TaskType != a.TaskType) {
						continue
					}
					if !kwMatch(kw, s.Code, s.Name) {
						continue
					}
					matched = append(matched, toSceneBrief(s))
				}
				return paginate(matched, a.Page, a.PageSize), nil
			},
		},
		{
			Name:        "scene_get",
			Description: "按 ID 查询场景详情（编码、名称、类型、当前生效版本 ID 等）。",
			InputSchema: obj(map[string]any{"sceneId": sceneIDProp}, "sceneId"),
			Handler: withScene(false, func(a *sceneRef) (int64, int64) { return a.SceneID, 0 }, func(ctx context.Context, a sceneRef) (any, error) {
				s, err := uc.Get(ctx, a.SceneID)
				if err != nil {
					return nil, err
				}
				return toSceneOut(s), nil
			}),
		},
		{
			Name:        "scene_create",
			Description: "创建场景。sceneCode 为 2~63 位字母、数字、下划线、点或连字符且以字母或数字开头，工作空间内唯一，留空则自动生成 10 位小写字母；taskType 为 chat（推理，默认）或 embedding（嵌入），创建后不可修改。新场景无版本，需再调用 scene_version_create 与 scene_version_activate 才能被网关调用。",
			InputSchema: obj(map[string]any{
				"sceneCode":   strProp("场景编码，可选"),
				"name":        strProp("场景名称"),
				"description": strProp("场景描述"),
				"taskType":    enumProp("场景类型，创建后不可修改，默认 chat", "chat", "embedding"),
			}, "name"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var in struct {
					SceneCode   string `json:"sceneCode"`
					Name        string `json:"name"`
					Description string `json:"description"`
					TaskType    string `json:"taskType"`
				}
				if err := args(raw, &in); err != nil {
					return nil, err
				}
				s, err := uc.Create(ctx, in.SceneCode, in.Name, in.Description, in.TaskType)
				if err != nil {
					return nil, err
				}
				return toSceneOut(s), nil
			},
		},
		{
			Name:        "scene_update",
			Description: "修改场景的名称、描述与编码（整体覆盖，name 必填）。sceneCode 留空表示不变；修改编码会影响按旧编码调用的网关调用方。taskType 若传入必须与现有一致，场景类型创建后不可修改。",
			InputSchema: obj(map[string]any{
				"sceneId":     sceneIDProp,
				"sceneCode":   strProp("新场景编码，留空不变"),
				"name":        strProp("场景名称"),
				"description": strProp("场景描述"),
				"taskType":    enumProp("可选；传入时须与现有类型一致", "chat", "embedding"),
			}, "sceneId", "name"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var in struct {
					SceneID     int64  `json:"sceneId"`
					SceneCode   string `json:"sceneCode"`
					Name        string `json:"name"`
					Description string `json:"description"`
					TaskType    string `json:"taskType"`
				}
				if err := args(raw, &in); err != nil {
					return nil, err
				}
				if err := needID(in.SceneID, "sceneId"); err != nil {
					return nil, err
				}
				s, err := uc.Update(ctx, in.SceneID, in.SceneCode, in.Name, in.Description, in.TaskType)
				if err != nil {
					return nil, err
				}
				return toSceneOut(s), nil
			},
		},
		{
			Name:        "scene_delete",
			Description: "删除场景及其全部版本，不可恢复；删除后按该场景编码的网关调用立即失败。请先确认无调用方依赖。",
			InputSchema: obj(map[string]any{"sceneId": sceneIDProp}, "sceneId"),
			Handler: withScene(false, func(a *sceneRef) (int64, int64) { return a.SceneID, 0 }, func(ctx context.Context, a sceneRef) (any, error) {
				if err := uc.Delete(ctx, a.SceneID); err != nil {
					return nil, err
				}
				return map[string]any{"deleted": true, "sceneId": a.SceneID}, nil
			}),
		},
		{
			Name:        "scene_copy",
			Description: "复制场景及其全部版本：名称加「 副本」、编码加「_copy」，归档状态保留，原生效版本对应的新版本同样为生效。返回新场景。",
			InputSchema: obj(map[string]any{"sceneId": sceneIDProp}, "sceneId"),
			Handler: withScene(false, func(a *sceneRef) (int64, int64) { return a.SceneID, 0 }, func(ctx context.Context, a sceneRef) (any, error) {
				s, err := uc.Copy(ctx, a.SceneID)
				if err != nil {
					return nil, err
				}
				return toSceneOut(s), nil
			}),
		},
		{
			Name: "scene_version_list",
			Description: "分页列出场景的版本（按版本号倒序，首项为最新），每项含相对上一版本的变更字段 changedFields。" +
				"支持 status 过滤（active/archived）；pageSize 默认 20，最大 200。返回 total、page、pageSize 与 items。",
			InputSchema: obj(mergeProps(map[string]any{
				"sceneId": sceneIDProp,
				"status":  enumProp("按版本状态过滤，可选", domain.VersionActive, domain.VersionArchived),
			}, pageProps(20, 200)), "sceneId"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					pageArgs
					sceneRef
					Status string `json:"status"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if err := needID(a.SceneID, "sceneId"); err != nil {
					return nil, err
				}
				a.normalize(20, 200)
				items, err := uc.ListVersions(ctx, a.SceneID)
				if err != nil {
					return nil, err
				}
				changes := admin.VersionChanges(items)
				matched := make([]versionOut, 0, len(items))
				for i := range items {
					if a.Status != "" && items[i].Status != a.Status {
						continue
					}
					o := toVersionOut(&items[i])
					o.ChangedFields = changes[items[i].ID]
					matched = append(matched, o)
				}
				return paginate(matched, a.Page, a.PageSize), nil
			},
		},
		{
			Name:        "scene_version_get",
			Description: "查询场景某个版本的完整配置（提示词模板、变量、参数、模型、降级、超时、重试、状态）。",
			InputSchema: obj(map[string]any{"sceneId": sceneIDProp, "versionId": versionIDProp}, "sceneId", "versionId"),
			Handler: withScene(true, refIDs, func(ctx context.Context, a sceneRef) (any, error) {
				v, err := uc.GetVersion(ctx, a.SceneID, a.VersionID)
				if err != nil {
					return nil, err
				}
				return toVersionOut(v), nil
			}),
		},
		{
			Name:        "scene_version_create",
			Description: "为场景新增一个版本（版本号自增）。新版本不会自动生效，需调用 scene_version_activate。配置与当前最新版本完全一致时拒绝。推理场景须提供 promptTemplate，模板变量须在 variableDefs 声明；嵌入场景忽略模板、变量与参数。",
			InputSchema: versionSchema(false),
			Handler: withScene(false, func(a *versionArgs) (int64, int64) { return a.SceneID, 0 }, func(ctx context.Context, a versionArgs) (any, error) {
				v, err := uc.CreateVersion(ctx, a.SceneID, a.input())
				if err != nil {
					return nil, err
				}
				return toVersionOut(v), nil
			}),
		},
		{
			Name:        "scene_version_update",
			Description: "原地覆盖某版本的配置（整体覆盖，不生成新版本、版本号不变）。已归档版本不可修改；若该版本是当前生效版本，修改立即作用于网关调用。",
			InputSchema: versionSchema(true),
			Handler: withScene(true, func(a *versionArgs) (int64, int64) { return a.SceneID, a.VersionID }, func(ctx context.Context, a versionArgs) (any, error) {
				v, err := uc.UpdateVersion(ctx, a.SceneID, a.VersionID, a.input())
				if err != nil {
					return nil, err
				}
				return toVersionOut(v), nil
			}),
		},
		{
			Name:        "scene_version_compare",
			Description: "对比同一场景的两个版本，返回两个版本的完整配置 a、b 与逐字段差异 diffs（different 为 true 表示该字段不同）。",
			InputSchema: obj(map[string]any{"sceneId": sceneIDProp, "versionIdA": versionIDProp, "versionIdB": versionIDProp}, "sceneId", "versionIdA", "versionIdB"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var in struct {
					SceneID    int64 `json:"sceneId"`
					VersionIDA int64 `json:"versionIdA"`
					VersionIDB int64 `json:"versionIdB"`
				}
				if err := args(raw, &in); err != nil {
					return nil, err
				}
				for _, c := range []struct {
					v int64
					n string
				}{{in.SceneID, "sceneId"}, {in.VersionIDA, "versionIdA"}, {in.VersionIDB, "versionIdB"}} {
					if err := needID(c.v, c.n); err != nil {
						return nil, err
					}
				}
				a, b, diffs, err := uc.Compare(ctx, in.SceneID, in.VersionIDA, in.VersionIDB)
				if err != nil {
					return nil, err
				}
				if diffs == nil {
					diffs = []admin.VersionDiff{}
				}
				return map[string]any{"a": toVersionOut(a), "b": toVersionOut(b), "diffs": diffs}, nil
			},
		},
		{
			Name:        "scene_version_activate",
			Description: "将指定版本设为场景的生效版本（上线新版本或回退历史版本均用此工具）。立即生效于网关调用，并记录一条切换历史；已归档版本不能生效；目标已是生效版本时无操作。",
			InputSchema: obj(map[string]any{"sceneId": sceneIDProp, "versionId": versionIDProp}, "sceneId", "versionId"),
			Handler: withScene(true, refIDs, func(ctx context.Context, a sceneRef) (any, error) {
				if err := uc.Activate(ctx, a.SceneID, a.VersionID); err != nil {
					return nil, err
				}
				return map[string]any{"activated": true, "sceneId": a.SceneID, "versionId": a.VersionID}, nil
			}),
		},
		{
			Name:        "scene_version_archive",
			Description: "归档某个版本（归档后不可修改或设为生效）。当前生效版本不能归档，需先切换生效版本。",
			InputSchema: obj(map[string]any{"sceneId": sceneIDProp, "versionId": versionIDProp}, "sceneId", "versionId"),
			Handler: withScene(true, refIDs, func(ctx context.Context, a sceneRef) (any, error) {
				if err := uc.Archive(ctx, a.SceneID, a.VersionID); err != nil {
					return nil, err
				}
				return map[string]any{"archived": true, "sceneId": a.SceneID, "versionId": a.VersionID}, nil
			}),
		},
		{
			Name: "scene_activation_list",
			Description: "分页查询场景的生效版本切换历史（最新在前），含切换前后版本 ID、操作人与时间。" +
				"pageSize 默认 20，最大 200。返回 total、page、pageSize 与 items。",
			InputSchema: obj(mergeProps(map[string]any{"sceneId": sceneIDProp}, pageProps(20, 200)), "sceneId"),
			Handler: func(ctx context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					pageArgs
					sceneRef
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if err := needID(a.SceneID, "sceneId"); err != nil {
					return nil, err
				}
				a.normalize(20, 200)
				items, err := uc.ListActivations(ctx, a.SceneID)
				if err != nil {
					return nil, err
				}
				matched := make([]activationOut, 0, len(items))
				for _, it := range items {
					matched = append(matched, activationOut{ID: it.ID, FromVersionID: it.FromVersionID, ToVersionID: it.ToVersionID, Operator: it.Operator, CreatedAt: it.CreatedAt})
				}
				return paginate(matched, a.Page, a.PageSize), nil
			},
		},
	}
}
