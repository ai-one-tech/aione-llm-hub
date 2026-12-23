package admin

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

const (
	autoCodeLen      = 10
	autoCodeAttempts = 5
)

// genSceneCode 生成 10 位小写字母编码。
func genSceneCode() (string, error) {
	b := make([]byte, autoCodeLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = 'a' + b[i]%26
	}
	return string(b), nil
}

var sceneCodeRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{1,62}$`)

// SceneUsecase Scene 与版本管理用例（工作空间取自 ctx）。
type SceneUsecase struct {
	repo  port.SceneRepository
	cache port.SceneInvalidator
	// 导入导出时在模型 ID 与供应商定位信息间转换，由 SetModelResolver 注入。
	providers port.ProviderRepository
	models    port.ModelRepository
	rec       port.AuditRecorder
}

// WithAudit 注入审计记录器（用于导入汇总）。
func (u *SceneUsecase) WithAudit(rec port.AuditRecorder) *SceneUsecase {
	u.rec = rec
	return u
}

func NewSceneUsecase(repo port.SceneRepository, cache port.SceneInvalidator) *SceneUsecase {
	return &SceneUsecase{repo: repo, cache: cache}
}

// VersionInput 新建版本的输入。
type VersionInput struct {
	Messages        []domain.PromptMessage
	Variables       []domain.VariableDef
	Params          map[string]any
	ModelID         int64
	FallbackModelID *int64
	TimeoutMS       int32
	RetryTimes      int32
	Remark          string
	// ExpectLatestVersionID 乐观锁：提交时编辑者看到的最新版本 ID（0 表示尚无版本），
	// 与当前最新版本不一致则拒绝，避免并发编辑互相覆盖；为空则不校验。
	ExpectLatestVersionID *int64
}

func (u *SceneUsecase) invalidate(ctx context.Context, code string) {
	if ws, ok := reqctx.WorkspaceID(ctx); ok {
		u.cache.Invalidate(ws, code)
	}
}

func (u *SceneUsecase) List(ctx context.Context) ([]domain.Scene, error) {
	items, err := u.repo.List(ctx)
	return items, mapRepoErr(err, "", "")
}

func (u *SceneUsecase) Get(ctx context.Context, id int64) (*domain.Scene, error) {
	s, err := u.repo.Get(ctx, id)
	return s, mapRepoErr(err, "Scene 不存在", "")
}

// Create code 留空时自动生成 10 位小写字母编码，冲突（唯一索引）则重试。
// taskType 留空视为推理场景（chat）；类型创建后不可修改。
func (u *SceneUsecase) Create(ctx context.Context, code, name, description, taskType string) (*domain.Scene, error) {
	name = strings.TrimSpace(name)
	code = strings.TrimSpace(code)
	if name == "" {
		return nil, apperr.BadRequest("name 不能为空")
	}
	if taskType == "" {
		taskType = domain.SceneTaskChat
	}
	if !domain.ValidSceneTask(taskType) {
		return nil, apperr.BadRequest("场景类型仅支持 chat（推理）或 embedding（嵌入）")
	}
	auto := code == ""
	if !auto && !sceneCodeRe.MatchString(code) {
		return nil, apperr.BadRequest("sceneCode 需为 2~63 位字母、数字、下划线、点或连字符，且以字母或数字开头")
	}
	for i := 0; ; i++ {
		if auto {
			var err error
			if code, err = genSceneCode(); err != nil {
				return nil, apperr.Internal(err)
			}
		}
		s, err := u.repo.Create(ctx, &domain.Scene{Code: code, Name: name, Description: description, TaskType: taskType, CreatedBy: reqctx.Operator(ctx)})
		if auto && errors.Is(err, domain.ErrConflict) && i+1 < autoCodeAttempts {
			continue
		}
		return s, mapRepoErr(err, "", "sceneCode 已存在")
	}
}

// Update 修改名称、描述与场景编码；code 留空表示保持不变。编码变更后新旧编码的缓存均需失效。
// taskType 非空且与现有类型不一致时拒绝：场景类型创建后不可修改。
func (u *SceneUsecase) Update(ctx context.Context, id int64, code, name, description, taskType string) (*domain.Scene, error) {
	name = strings.TrimSpace(name)
	code = strings.TrimSpace(code)
	if name == "" {
		return nil, apperr.BadRequest("name 不能为空")
	}
	old, err := u.repo.Get(ctx, id)
	if err != nil {
		return nil, mapRepoErr(err, "Scene 不存在", "")
	}
	if taskType != "" && taskType != sceneTaskOf(old) {
		return nil, apperr.BadRequest("场景类型创建后不可修改")
	}
	if code == "" {
		code = old.Code
	} else if !sceneCodeRe.MatchString(code) {
		return nil, apperr.BadRequest("sceneCode 需为 2~63 位字母、数字、下划线、点或连字符，且以字母或数字开头")
	}
	s, err := u.repo.Update(ctx, id, code, name, description)
	if err != nil {
		return nil, mapRepoErr(err, "Scene 不存在", "sceneCode 已存在")
	}
	if code != old.Code {
		u.invalidate(ctx, old.Code)
		u.invalidate(ctx, code)
	}
	return s, nil
}

// Copy 复制场景及其全部版本配置：名称加「 副本」、编码加「_copy」；
// 版本按原顺序重建（保留归档状态），原生效版本对应的新版本同样设为生效。
// 非单事务：中途失败时尽力删除半成品场景。
func (u *SceneUsecase) Copy(ctx context.Context, id int64) (*domain.Scene, error) {
	src, err := u.repo.Get(ctx, id)
	if err != nil {
		return nil, mapRepoErr(err, "Scene 不存在", "")
	}
	versions, err := u.repo.ListVersions(ctx, id) // 倒序
	if err != nil {
		return nil, apperr.Internal(err)
	}
	ns, err := u.Create(ctx, src.Code+"_copy", src.Name+" 副本", src.Description, sceneTaskOf(src))
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*domain.Scene, error) {
		_ = u.repo.Delete(ctx, ns.ID)
		return nil, err
	}
	var activeNew int64
	for i := len(versions) - 1; i >= 0; i-- {
		ov := versions[i]
		nv := ov
		nv.CreatedBy = reqctx.Operator(ctx)
		created, err := u.repo.CreateVersion(ctx, ns.ID, &nv, nil)
		if err != nil {
			return fail(mapRepoErr(err, "Scene 不存在", ""))
		}
		if ov.Status == domain.VersionArchived {
			if err := u.repo.ArchiveVersion(ctx, ns.ID, created.ID); err != nil {
				return fail(apperr.Internal(err))
			}
		}
		if src.ActiveVersionID != nil && *src.ActiveVersionID == ov.ID {
			activeNew = created.ID
		}
	}
	if activeNew != 0 {
		if err := u.repo.Activate(ctx, ns.ID, activeNew, reqctx.Operator(ctx)); err != nil {
			return fail(apperr.Internal(err))
		}
		u.invalidate(ctx, ns.Code)
	}
	return u.repo.Get(ctx, ns.ID)
}

func (u *SceneUsecase) Delete(ctx context.Context, id int64) error {
	s, err := u.repo.Get(ctx, id)
	if err != nil {
		return mapRepoErr(err, "Scene 不存在", "")
	}
	if err := u.repo.Delete(ctx, id); err != nil {
		return mapRepoErr(err, "Scene 不存在", "")
	}
	u.invalidate(ctx, s.Code)
	return nil
}

func (u *SceneUsecase) usableModel(ctx context.Context, id int64, label string) error {
	ok, err := u.repo.ModelUsable(ctx, id)
	if err != nil {
		return apperr.Internal(err)
	}
	if !ok {
		return apperr.BadRequest(label + "不存在或已停用")
	}
	return nil
}

// sceneTaskOf 场景类型；空值（历史数据/测试替身）视为推理场景。
func sceneTaskOf(s *domain.Scene) string {
	if s.TaskType == "" {
		return domain.SceneTaskChat
	}
	return s.TaskType
}

// validateVersion 校验并规整版本输入（新建与修改共用）。
// 嵌入场景不含提示词模板、变量与调用参数（请求体由调用方透传），这些字段一律清空。
func (u *SceneUsecase) validateVersion(ctx context.Context, taskType string, in *VersionInput) error {
	if taskType == domain.SceneTaskEmbedding {
		in.Messages, in.Variables, in.Params = []domain.PromptMessage{}, []domain.VariableDef{}, map[string]any{}
	} else if err := domain.ValidateTemplate(in.Messages, in.Variables); err != nil {
		return apperr.BadRequest(err.Error())
	}
	if in.TimeoutMS <= 0 {
		in.TimeoutMS = 60000
	}
	if in.RetryTimes < 0 || in.RetryTimes > 5 {
		return apperr.BadRequest("retryTimes 取值范围 0~5")
	}
	if err := u.usableModel(ctx, in.ModelID, "模型"); err != nil {
		return err
	}
	if in.FallbackModelID != nil {
		if *in.FallbackModelID == in.ModelID {
			return apperr.BadRequest("降级模型不能与主模型相同")
		}
		if err := u.usableModel(ctx, *in.FallbackModelID, "降级模型"); err != nil {
			return err
		}
	}
	return nil
}

func (in VersionInput) toDomain(createdBy string) *domain.SceneVersion {
	return &domain.SceneVersion{
		Messages: in.Messages, Variables: in.Variables, Params: in.Params, ModelID: in.ModelID,
		FallbackModelID: in.FallbackModelID, TimeoutMS: in.TimeoutMS, RetryTimes: in.RetryTimes,
		Remark: in.Remark, CreatedBy: createdBy,
	}
}

// errNoChange 内容与已有版本完全一致时不再生成新版本。
func errNoChange(versionNo int32) error {
	return apperr.BadRequest(fmt.Sprintf("配置与 v%d 完全一致，未生成新版本", versionNo))
}

// CreateVersion 保存即生成新版本；内容与当前最新版本完全一致时拒绝（避免无意义版本）。
func (u *SceneUsecase) CreateVersion(ctx context.Context, sceneID int64, in VersionInput) (*domain.SceneVersion, error) {
	sc, err := u.repo.Get(ctx, sceneID)
	if err != nil {
		return nil, mapRepoErr(err, "Scene 不存在", "")
	}
	if err := u.validateVersion(ctx, sceneTaskOf(sc), &in); err != nil {
		return nil, err
	}
	nv := in.toDomain(reqctx.Operator(ctx))
	existing, err := u.repo.ListVersions(ctx, sceneID) // 按版本号倒序，首项即最新
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if len(existing) > 0 && SameContent(&existing[0], nv) {
		return nil, errNoChange(existing[0].VersionNo)
	}
	v, err := u.repo.CreateVersion(ctx, sceneID, nv, in.ExpectLatestVersionID)
	return v, mapRepoErr(err, "Scene 不存在", "已有新版本，请刷新后基于最新版本重新编辑")
}

// UpdateVersion 原地更新：直接覆盖该版本的配置，不生成新版本、版本号不变；
// 若该版本正是生效版本，立即使缓存失效。已归档版本不可修改。
func (u *SceneUsecase) UpdateVersion(ctx context.Context, sceneID, versionID int64, in VersionInput) (*domain.SceneVersion, error) {
	sc, err := u.repo.Get(ctx, sceneID)
	if err != nil {
		return nil, mapRepoErr(err, "Scene 不存在", "")
	}
	base, err := u.repo.GetVersion(ctx, sceneID, versionID)
	if err != nil {
		return nil, mapRepoErr(err, "版本不存在", "")
	}
	if base.Status == domain.VersionArchived {
		return nil, apperr.Conflict("已归档版本不能修改")
	}
	if err := u.validateVersion(ctx, sceneTaskOf(sc), &in); err != nil {
		return nil, err
	}
	v, err := u.repo.UpdateVersion(ctx, sceneID, versionID, in.toDomain(base.CreatedBy))
	if err != nil {
		return nil, mapRepoErr(err, "版本不存在", "")
	}
	if sc.ActiveVersionID != nil && *sc.ActiveVersionID == versionID {
		u.invalidate(ctx, sc.Code)
	}
	return v, nil
}

func (u *SceneUsecase) ListVersions(ctx context.Context, sceneID int64) ([]domain.SceneVersion, error) {
	if _, err := u.repo.Get(ctx, sceneID); err != nil {
		return nil, mapRepoErr(err, "Scene 不存在", "")
	}
	items, err := u.repo.ListVersions(ctx, sceneID)
	return items, mapRepoErr(err, "", "")
}

// VersionChanges 为按版本号倒序的版本列表计算"相对上一版本"的变更字段；
// 返回 map 的 key 为版本 ID，首个版本无记录。
func VersionChanges(items []domain.SceneVersion) map[int64][]string {
	out := make(map[int64][]string, len(items))
	for i := range items {
		if i+1 < len(items) {
			out[items[i].ID] = ChangedFields(&items[i+1], &items[i])
		}
	}
	return out
}

// ListActivations 生效切换历史（最新在前）。
func (u *SceneUsecase) ListActivations(ctx context.Context, sceneID int64) ([]domain.SceneActivation, error) {
	if _, err := u.repo.Get(ctx, sceneID); err != nil {
		return nil, mapRepoErr(err, "Scene 不存在", "")
	}
	items, err := u.repo.ListActivations(ctx, sceneID)
	return items, mapRepoErr(err, "", "")
}

func (u *SceneUsecase) GetVersion(ctx context.Context, sceneID, versionID int64) (*domain.SceneVersion, error) {
	v, err := u.repo.GetVersion(ctx, sceneID, versionID)
	return v, mapRepoErr(err, "版本不存在", "")
}

// Activate 激活指定版本（新版本上线或切回历史版本均为此操作）：版本必须未归档；
// 切换事件（from → to、操作人、时间）由仓储在同一事务内追加；立即使缓存失效。
// 目标已是生效版本时为空操作。
func (u *SceneUsecase) Activate(ctx context.Context, sceneID, versionID int64) error {
	s, err := u.repo.Get(ctx, sceneID)
	if err != nil {
		return mapRepoErr(err, "Scene 不存在", "")
	}
	v, err := u.repo.GetVersion(ctx, sceneID, versionID)
	if err != nil {
		return mapRepoErr(err, "版本不存在", "")
	}
	if v.Status == domain.VersionArchived {
		return apperr.Conflict("已归档版本不能设为生效")
	}
	if s.ActiveVersionID != nil && *s.ActiveVersionID == versionID {
		return nil
	}
	if err := u.repo.Activate(ctx, sceneID, versionID, reqctx.Operator(ctx)); err != nil {
		return mapRepoErr(err, "Scene 不存在", "")
	}
	u.invalidate(ctx, s.Code)
	return nil
}

// Archive 归档版本；当前生效版本不能归档。
func (u *SceneUsecase) Archive(ctx context.Context, sceneID, versionID int64) error {
	s, err := u.repo.Get(ctx, sceneID)
	if err != nil {
		return mapRepoErr(err, "Scene 不存在", "")
	}
	if s.ActiveVersionID != nil && *s.ActiveVersionID == versionID {
		return apperr.Conflict("当前生效版本不能归档，请先切换生效版本")
	}
	err = u.repo.ArchiveVersion(ctx, sceneID, versionID)
	if errors.Is(err, domain.ErrNotFound) {
		return apperr.NotFound("版本不存在")
	}
	if err != nil {
		return apperr.Internal(err)
	}
	return nil
}

// VersionDiff 两个版本逐字段对比结果。
type VersionDiff struct {
	Field     string `json:"field"`
	A         any    `json:"a"`
	B         any    `json:"b"`
	Different bool   `json:"different"`
}

// Compare 对比两个版本的配置字段。
func (u *SceneUsecase) Compare(ctx context.Context, sceneID, a, b int64) (*domain.SceneVersion, *domain.SceneVersion, []VersionDiff, error) {
	va, err := u.repo.GetVersion(ctx, sceneID, a)
	if err != nil {
		return nil, nil, nil, mapRepoErr(err, "版本不存在", "")
	}
	vb, err := u.repo.GetVersion(ctx, sceneID, b)
	if err != nil {
		return nil, nil, nil, mapRepoErr(err, "版本不存在", "")
	}
	return va, vb, DiffVersions(va, vb), nil
}
