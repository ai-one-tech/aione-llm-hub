package admin

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

var sceneCodeRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{1,62}$`)

// SceneUsecase Scene 与版本管理用例（工作空间取自 ctx）。
type SceneUsecase struct {
	repo  port.SceneRepository
	cache port.SceneInvalidator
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

func (u *SceneUsecase) Create(ctx context.Context, code, name, description string) (*domain.Scene, error) {
	name = strings.TrimSpace(name)
	if !sceneCodeRe.MatchString(code) {
		return nil, apperr.BadRequest("sceneCode 需为 2~63 位字母、数字、下划线、点或连字符，且以字母或数字开头")
	}
	if name == "" {
		return nil, apperr.BadRequest("name 不能为空")
	}
	s, err := u.repo.Create(ctx, &domain.Scene{Code: code, Name: name, Description: description, CreatedBy: reqctx.Operator(ctx)})
	return s, mapRepoErr(err, "", "sceneCode 已存在")
}

func (u *SceneUsecase) Update(ctx context.Context, id int64, name, description string) (*domain.Scene, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, apperr.BadRequest("name 不能为空")
	}
	s, err := u.repo.Update(ctx, id, name, description)
	return s, mapRepoErr(err, "Scene 不存在", "")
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

// CreateVersion 保存即生成新版本；内容不可变。
func (u *SceneUsecase) CreateVersion(ctx context.Context, sceneID int64, in VersionInput) (*domain.SceneVersion, error) {
	if _, err := u.repo.Get(ctx, sceneID); err != nil {
		return nil, mapRepoErr(err, "Scene 不存在", "")
	}
	if err := domain.ValidateTemplate(in.Messages, in.Variables); err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if in.TimeoutMS <= 0 {
		in.TimeoutMS = 60000
	}
	if in.RetryTimes < 0 || in.RetryTimes > 5 {
		return nil, apperr.BadRequest("retryTimes 取值范围 0~5")
	}
	if err := u.usableModel(ctx, in.ModelID, "模型"); err != nil {
		return nil, err
	}
	if in.FallbackModelID != nil {
		if *in.FallbackModelID == in.ModelID {
			return nil, apperr.BadRequest("降级模型不能与主模型相同")
		}
		if err := u.usableModel(ctx, *in.FallbackModelID, "降级模型"); err != nil {
			return nil, err
		}
	}
	v, err := u.repo.CreateVersion(ctx, sceneID, &domain.SceneVersion{
		Messages: in.Messages, Variables: in.Variables, Params: in.Params, ModelID: in.ModelID,
		FallbackModelID: in.FallbackModelID, TimeoutMS: in.TimeoutMS, RetryTimes: in.RetryTimes,
		Remark: in.Remark, CreatedBy: reqctx.Operator(ctx),
	})
	return v, mapRepoErr(err, "Scene 不存在", "")
}

func (u *SceneUsecase) ListVersions(ctx context.Context, sceneID int64) ([]domain.SceneVersion, error) {
	if _, err := u.repo.Get(ctx, sceneID); err != nil {
		return nil, mapRepoErr(err, "Scene 不存在", "")
	}
	items, err := u.repo.ListVersions(ctx, sceneID)
	return items, mapRepoErr(err, "", "")
}

func (u *SceneUsecase) GetVersion(ctx context.Context, sceneID, versionID int64) (*domain.SceneVersion, error) {
	v, err := u.repo.GetVersion(ctx, sceneID, versionID)
	return v, mapRepoErr(err, "版本不存在", "")
}

// Activate 设为生效（含回滚）：版本必须未归档；记录操作人与时间；立即使缓存失效。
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
