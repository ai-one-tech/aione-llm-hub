package admin

import (
	"context"
	"fmt"
	"strings"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

// SceneTransferVersion 场景导出包的格式版本。
const SceneTransferVersion = 1

// SetModelResolver 注入供应商/模型仓储，场景导入导出据此在模型 ID 与「协议类型 + baseUrl + 上游 modelId」间互转。
func (u *SceneUsecase) SetModelResolver(p port.ProviderRepository, m port.ModelRepository) {
	u.providers, u.models = p, m
}

// ModelRef 跨工作空间的模型引用：模型 ID 在目标环境不存在，改用供应商协议、地址与上游模型标识定位。
type ModelRef struct {
	Type    string `json:"type"`    // 供应商协议类型
	BaseURL string `json:"baseUrl"` // 供应商地址
	ModelID string `json:"modelId"` // 上游模型标识
}

func (r ModelRef) key() string {
	return r.Type + "\x00" + normBaseURL(r.BaseURL) + "\x00" + r.ModelID
}

func normBaseURL(s string) string { return strings.TrimRight(strings.TrimSpace(s), "/") }

// SceneTransferVer 导出包中的一个版本。
type SceneTransferVer struct {
	VersionNo  int32                  `json:"versionNo"`
	Messages   []domain.PromptMessage `json:"promptTemplate"`
	Variables  []domain.VariableDef   `json:"variableDefs"`
	Params     map[string]any         `json:"params"`
	Model      ModelRef               `json:"model"`
	Fallback   *ModelRef              `json:"fallbackModel,omitempty"`
	TimeoutMS  int32                  `json:"timeoutMs"`
	RetryTimes int32                  `json:"retryTimes"`
	Status     string                 `json:"status"`
	Remark     string                 `json:"remark"`
	Active     bool                   `json:"active"` // 是否为生效版本
}

// SceneTransferItem 导出包中的一个场景。
type SceneTransferItem struct {
	Code        string             `json:"sceneCode"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	TaskType    string             `json:"taskType"`
	Versions    []SceneTransferVer `json:"versions"` // 按版本号升序
}

// ModelMapping 导入时为找不到的模型指定替代：TargetModelID 为当前工作空间内已有模型。
type ModelMapping struct {
	ModelRef
	TargetModelID int64 `json:"targetModelId"`
}

// SceneTransferData 场景导出包；导入时 ModelMappings 为可选的替代映射。
type SceneTransferData struct {
	Version       int                 `json:"version"`
	Scenes        []SceneTransferItem `json:"scenes"`
	ModelMappings []ModelMapping      `json:"modelMappings,omitempty"`
}

// SceneImportSkipped 未导入的场景及原因。
type SceneImportSkipped struct {
	SceneCode string `json:"sceneCode"`
	Name      string `json:"name"`
	Reason    string `json:"reason"`
}

// SceneImportResult 导入结果。Unresolved 非空表示存在找不到的模型，此时不导入任何场景，
// 调用方需为其指定替代（ModelMappings）后重试，或放弃导入。
type SceneImportResult struct {
	Imported   []string             `json:"imported"` // 已导入的 sceneCode
	Skipped    []SceneImportSkipped `json:"skipped"`
	Unresolved []ModelRef           `json:"unresolved"`
}

// modelRefOf 解析模型引用；where 描述引用位置（场景/版本/主备模型），用于在找不到时给出明确提示。
func (u *SceneUsecase) modelRefOf(ctx context.Context, id int64, cache map[int64]ModelRef, where string) (ModelRef, error) {
	if r, ok := cache[id]; ok {
		return r, nil
	}
	m, err := u.models.Get(ctx, id)
	if err != nil {
		return ModelRef{}, mapRepoErr(err, fmt.Sprintf("%s引用的模型不存在或已被删除（模型 ID %d），请先在版本管理中改用其他模型", where, id), "")
	}
	p, err := u.providers.Get(ctx, m.ProviderID)
	if err != nil {
		return ModelRef{}, mapRepoErr(err, fmt.Sprintf("%s引用的模型所属供应商不存在或已被删除（模型 ID %d）", where, id), "")
	}
	r := ModelRef{Type: p.Type, BaseURL: normBaseURL(p.BaseURL), ModelID: m.ModelID}
	cache[id] = r
	return r, nil
}

// Export 导出指定场景（含全部版本）；模型以协议类型、地址与上游标识表示，不含本地 ID。
func (u *SceneUsecase) Export(ctx context.Context, ids []int64) (*SceneTransferData, error) {
	return u.export(ctx, ids, false)
}

// export onlyActive 为 true 时只处理生效版本，其余版本不解析模型，避免历史版本引用已删除模型而失败。
func (u *SceneUsecase) export(ctx context.Context, ids []int64, onlyActive bool) (*SceneTransferData, error) {
	if len(ids) == 0 {
		return nil, apperr.BadRequest("请选择要导出的场景")
	}
	cache := map[int64]ModelRef{}
	out := &SceneTransferData{Version: SceneTransferVersion, Scenes: []SceneTransferItem{}}
	for _, id := range ids {
		s, err := u.repo.Get(ctx, id)
		if err != nil {
			return nil, mapRepoErr(err, "Scene 不存在", "")
		}
		versions, err := u.repo.ListVersions(ctx, id) // 倒序
		if err != nil {
			return nil, apperr.Internal(err)
		}
		item := SceneTransferItem{Code: s.Code, Name: s.Name, Description: s.Description, TaskType: sceneTaskOf(s), Versions: []SceneTransferVer{}}
		for i := len(versions) - 1; i >= 0; i-- {
			v := versions[i]
			if onlyActive && (s.ActiveVersionID == nil || *s.ActiveVersionID != v.ID) {
				continue
			}
			tv := SceneTransferVer{
				VersionNo: v.VersionNo, Messages: v.Messages, Variables: v.Variables, Params: v.Params,
				TimeoutMS: v.TimeoutMS, RetryTimes: v.RetryTimes, Status: v.Status, Remark: v.Remark,
				Active: s.ActiveVersionID != nil && *s.ActiveVersionID == v.ID,
			}
			if tv.Messages == nil {
				tv.Messages = []domain.PromptMessage{}
			}
			if tv.Variables == nil {
				tv.Variables = []domain.VariableDef{}
			}
			if tv.Params == nil {
				tv.Params = map[string]any{}
			}
			where := fmt.Sprintf("场景「%s」(%s) 版本 v%d 的", s.Name, s.Code, v.VersionNo)
			if tv.Model, err = u.modelRefOf(ctx, v.ModelID, cache, where+"主模型"); err != nil {
				return nil, err
			}
			if v.FallbackModelID != nil {
				fb, err := u.modelRefOf(ctx, *v.FallbackModelID, cache, where+"备用模型")
				if err != nil {
					return nil, err
				}
				tv.Fallback = &fb
			}
			item.Versions = append(item.Versions, tv)
		}
		out.Scenes = append(out.Scenes, item)
	}
	return out, nil
}

// modelIndex 当前工作空间内「协议类型 + 地址 + 上游标识」到本地模型 ID 的索引。
func (u *SceneUsecase) modelIndex(ctx context.Context) (map[string]int64, map[int64]bool, error) {
	ps, err := u.providers.List(ctx)
	if err != nil {
		return nil, nil, apperr.Internal(err)
	}
	ms, err := u.models.List(ctx, nil)
	if err != nil {
		return nil, nil, apperr.Internal(err)
	}
	byProvider := make(map[int64]domain.Provider, len(ps))
	for _, p := range ps {
		byProvider[p.ID] = p
	}
	idx := make(map[string]int64, len(ms))
	exists := make(map[int64]bool, len(ms))
	for _, m := range ms {
		p, ok := byProvider[m.ProviderID]
		if !ok {
			continue
		}
		exists[m.ID] = true
		k := ModelRef{Type: p.Type, BaseURL: p.BaseURL, ModelID: m.ModelID}.key()
		if _, dup := idx[k]; !dup {
			idx[k] = m.ID
		}
	}
	return idx, exists, nil
}

// applyMappings 把用户指定的替代模型并入索引（已能匹配到的不覆盖）。
func applyMappings(idx map[string]int64, exists map[int64]bool, mappings []ModelMapping) error {
	for _, mp := range mappings {
		if !exists[mp.TargetModelID] {
			return apperr.BadRequest("所选替代模型不存在")
		}
		if _, ok := idx[mp.key()]; !ok {
			idx[mp.key()] = mp.TargetModelID
		}
	}
	return nil
}

// validateTransfer 校验导入包结构。
func validateTransfer(data *SceneTransferData) error {
	if data == nil || data.Version != SceneTransferVersion || len(data.Scenes) == 0 {
		return apperr.BadRequest("导入内容格式不正确")
	}
	for i := range data.Scenes {
		s := &data.Scenes[i]
		s.Code, s.Name = strings.TrimSpace(s.Code), strings.TrimSpace(s.Name)
		if s.TaskType == "" {
			s.TaskType = domain.SceneTaskChat
		}
		if s.Name == "" || !sceneCodeRe.MatchString(s.Code) || !domain.ValidSceneTask(s.TaskType) {
			return apperr.BadRequest(fmt.Sprintf("第 %d 个场景的 sceneCode / name / taskType 不合法", i+1))
		}
		for _, v := range s.Versions {
			if v.Model.Type == "" || v.Model.ModelID == "" {
				return apperr.BadRequest(fmt.Sprintf("场景「%s」的版本 v%d 缺少模型信息", s.Code, v.VersionNo))
			}
			if s.TaskType == domain.SceneTaskChat {
				if err := domain.ValidateTemplate(v.Messages, v.Variables); err != nil {
					return apperr.BadRequest(fmt.Sprintf("场景「%s」v%d：%s", s.Code, v.VersionNo, err.Error()))
				}
			}
		}
	}
	return nil
}

// Import 导入场景包。sceneCode 已存在的场景忽略并记入 Skipped；
// 其余场景所用模型先按「协议类型 + 地址 + 上游标识」匹配，匹配不到的由 ModelMappings 指定替代，
// 仍有缺失则不导入任何场景，仅返回 Unresolved。
func (u *SceneUsecase) Import(ctx context.Context, data *SceneTransferData) (*SceneImportResult, error) {
	if err := validateTransfer(data); err != nil {
		return nil, err
	}
	idx, exists, err := u.modelIndex(ctx)
	if err != nil {
		return nil, err
	}
	if err := applyMappings(idx, exists, data.ModelMappings); err != nil {
		return nil, err
	}
	old, err := u.repo.List(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	taken := make(map[string]bool, len(old))
	for _, s := range old {
		taken[s.Code] = true
	}

	res := &SceneImportResult{Imported: []string{}, Skipped: []SceneImportSkipped{}, Unresolved: []ModelRef{}}
	todo := make([]SceneTransferItem, 0, len(data.Scenes))
	seen := map[string]bool{}
	missing := map[string]bool{}
	for _, s := range data.Scenes {
		if taken[s.Code] || seen[s.Code] {
			res.Skipped = append(res.Skipped, SceneImportSkipped{SceneCode: s.Code, Name: s.Name, Reason: "场景已存在"})
			continue
		}
		seen[s.Code] = true
		todo = append(todo, s)
		for _, v := range s.Versions {
			for _, r := range []*ModelRef{&v.Model, v.Fallback} {
				if r == nil {
					continue
				}
				if _, ok := idx[r.key()]; !ok && !missing[r.key()] {
					missing[r.key()] = true
					res.Unresolved = append(res.Unresolved, ModelRef{Type: r.Type, BaseURL: normBaseURL(r.BaseURL), ModelID: r.ModelID})
				}
			}
		}
	}
	if len(res.Unresolved) > 0 {
		res.Skipped = []SceneImportSkipped{}
		return res, nil
	}
	// 逐个场景/版本的审计静默，导入结束后写一条汇总
	mctx := reqctx.WithAuditMuted(ctx)
	defer func() {
		emitAudit(ctx, u.rec, audit.Entry{
			Action: audit.ActionSceneImport, TargetType: "scene", TargetID: "batch",
			Summary: fmt.Sprintf("导入场景：成功 %d 个，跳过 %d 个", len(res.Imported), len(res.Skipped)),
			Detail:  map[string]any{"imported": capList(res.Imported, 200), "importedCount": len(res.Imported), "skippedCount": len(res.Skipped)},
		})
	}()
	for _, s := range todo {
		if _, err := u.importScene(mctx, s, idx); err != nil {
			reason := "导入失败"
			if ae := apperr.As(err); ae.Status != 500 {
				reason = ae.Message
			}
			res.Skipped = append(res.Skipped, SceneImportSkipped{SceneCode: s.Code, Name: s.Name, Reason: reason})
			continue
		}
		res.Imported = append(res.Imported, s.Code)
	}
	return res, nil
}

// importScene 创建场景并按原顺序重建全部版本（保留归档状态，原生效版本设为生效）；
// 非单事务，中途失败时尽力删除半成品场景。
func (u *SceneUsecase) importScene(ctx context.Context, s SceneTransferItem, idx map[string]int64) (string, error) {
	ns, err := u.Create(ctx, s.Code, s.Name, s.Description, s.TaskType)
	if err != nil {
		return "", err
	}
	fail := func(err error) (string, error) {
		_ = u.repo.Delete(ctx, ns.ID)
		return "", err
	}
	var activeID int64
	for _, v := range s.Versions {
		nv := &domain.SceneVersion{
			Messages: v.Messages, Variables: v.Variables, Params: v.Params, ModelID: idx[v.Model.key()],
			TimeoutMS: v.TimeoutMS, RetryTimes: v.RetryTimes, Remark: v.Remark, CreatedBy: reqctx.Operator(ctx),
		}
		if v.Fallback != nil {
			fb := idx[v.Fallback.key()]
			nv.FallbackModelID = &fb
		}
		if s.TaskType == domain.SceneTaskEmbedding {
			nv.Messages, nv.Variables, nv.Params = []domain.PromptMessage{}, []domain.VariableDef{}, map[string]any{}
		}
		if nv.Params == nil {
			nv.Params = map[string]any{}
		}
		if nv.TimeoutMS <= 0 {
			nv.TimeoutMS = 60000
		}
		created, err := u.repo.CreateVersion(ctx, ns.ID, nv, nil)
		if err != nil {
			return fail(mapRepoErr(err, "Scene 不存在", ""))
		}
		if v.Status == domain.VersionArchived {
			if err := u.repo.ArchiveVersion(ctx, ns.ID, created.ID); err != nil {
				return fail(apperr.Internal(err))
			}
		}
		if v.Active {
			activeID = created.ID
		}
	}
	if activeID != 0 {
		if err := u.repo.Activate(ctx, ns.ID, activeID, reqctx.Operator(ctx)); err != nil {
			return fail(apperr.Internal(err))
		}
		u.invalidate(ctx, ns.Code)
	}
	return ns.Code, nil
}
