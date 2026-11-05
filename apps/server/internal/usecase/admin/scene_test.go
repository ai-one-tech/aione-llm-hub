package admin

import (
	"context"
	"testing"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
)

type fakeSceneRepo struct {
	scene   *domain.Scene
	version *domain.SceneVersion
	list    []domain.SceneVersion
	created *domain.SceneVersion
	updated *domain.SceneVersion
}

func (f *fakeSceneRepo) List(context.Context) ([]domain.Scene, error)      { return nil, nil }
func (f *fakeSceneRepo) Get(context.Context, int64) (*domain.Scene, error) { return f.scene, nil }
func (f *fakeSceneRepo) Create(context.Context, *domain.Scene) (*domain.Scene, error) {
	return nil, nil
}
func (f *fakeSceneRepo) Update(context.Context, int64, string, string, string) (*domain.Scene, error) {
	return nil, nil
}
func (f *fakeSceneRepo) Delete(context.Context, int64) error { return nil }
func (f *fakeSceneRepo) CreateVersion(_ context.Context, _ int64, v *domain.SceneVersion, _ *int64) (*domain.SceneVersion, error) {
	f.created = v
	return v, nil
}
func (f *fakeSceneRepo) UpdateVersion(_ context.Context, _, _ int64, v *domain.SceneVersion) (*domain.SceneVersion, error) {
	f.updated = v
	return v, nil
}
func (f *fakeSceneRepo) ListActivations(context.Context, int64) ([]domain.SceneActivation, error) {
	return nil, nil
}
func (f *fakeSceneRepo) ListVersions(context.Context, int64) ([]domain.SceneVersion, error) {
	return f.list, nil
}
func (f *fakeSceneRepo) GetVersion(context.Context, int64, int64) (*domain.SceneVersion, error) {
	return f.version, nil
}
func (f *fakeSceneRepo) ArchiveVersion(context.Context, int64, int64) error   { return nil }
func (f *fakeSceneRepo) Activate(context.Context, int64, int64, string) error { return nil }
func (f *fakeSceneRepo) LoadRuntime(context.Context, int64, string) (*domain.SceneRuntime, error) {
	return nil, nil
}
func (f *fakeSceneRepo) LoadVersionRuntime(context.Context, int64, string, int32) (*domain.SceneRuntime, error) {
	return nil, nil
}
func (f *fakeSceneRepo) ListInfos(context.Context, int64) ([]domain.SceneInfo, error) {
	return nil, nil
}
func (f *fakeSceneRepo) ModelUsable(context.Context, int64) (bool, error) { return true, nil }

type noopInv struct{}

func (noopInv) Invalidate(int64, string) {}
func (noopInv) InvalidateAll()           {}

func TestArchiveActiveVersionConflict(t *testing.T) {
	id := int64(3)
	u := NewSceneUsecase(&fakeSceneRepo{scene: &domain.Scene{ActiveVersionID: &id}}, noopInv{})
	if ae := apperr.As(u.Archive(context.Background(), 1, 3)); ae.Status != 409 {
		t.Fatalf("归档生效版本应 409: %v", ae)
	}
}

func TestActivateArchivedConflict(t *testing.T) {
	u := NewSceneUsecase(&fakeSceneRepo{scene: &domain.Scene{}, version: &domain.SceneVersion{Status: domain.VersionArchived}}, noopInv{})
	if ae := apperr.As(u.Activate(context.Background(), 1, 2)); ae.Status != 409 {
		t.Fatalf("归档版本不能生效: %v", ae)
	}
}

func TestDiffVersions(t *testing.T) {
	a := &domain.SceneVersion{ModelID: 1, TimeoutMS: 10}
	b := &domain.SceneVersion{ModelID: 2, TimeoutMS: 10}
	for _, d := range DiffVersions(a, b) {
		if d.Field == "modelId" && !d.Different || d.Field == "timeoutMs" && d.Different {
			t.Fatalf("差异判断错误: %+v", d)
		}
	}
}

func sampleVersion() domain.SceneVersion {
	return domain.SceneVersion{
		ID: 9, VersionNo: 3, ModelID: 1, TimeoutMS: 60000,
		Messages:  []domain.PromptMessage{{Role: "user", Content: "{{input}}"}},
		Variables: []domain.VariableDef{{Name: "input", Required: true}},
	}
}

func sampleInput() VersionInput {
	v := sampleVersion()
	return VersionInput{Messages: v.Messages, Variables: v.Variables, ModelID: v.ModelID, TimeoutMS: v.TimeoutMS}
}

func TestCreateVersionNoChangeRejected(t *testing.T) {
	latest := sampleVersion()
	repo := &fakeSceneRepo{scene: &domain.Scene{}, list: []domain.SceneVersion{latest}}
	u := NewSceneUsecase(repo, noopInv{})
	in := sampleInput()
	in.Remark = "仅备注不同也不算变更"
	_, err := u.CreateVersion(context.Background(), 1, in)
	if ae := apperr.As(err); err == nil || ae.Status != 400 {
		t.Fatalf("内容无变化应 400: %v", err)
	}
	if repo.created != nil {
		t.Fatal("无变化时不应写入新版本")
	}
}

func TestCreateVersionChangedWritten(t *testing.T) {
	latest := sampleVersion()
	repo := &fakeSceneRepo{scene: &domain.Scene{}, list: []domain.SceneVersion{latest}}
	u := NewSceneUsecase(repo, noopInv{})
	in := sampleInput()
	in.RetryTimes = 2
	if _, err := u.CreateVersion(context.Background(), 1, in); err != nil {
		t.Fatalf("有变化应成功: %v", err)
	}
	if repo.created == nil || repo.created.RetryTimes != 2 {
		t.Fatal("新版本未写入")
	}
}

func TestChangedFields(t *testing.T) {
	a := sampleVersion()
	b := sampleVersion()
	b.ModelID = 2
	b.Params = map[string]any{"temperature": 0.5}
	got := ChangedFields(&a, &b)
	if len(got) != 2 || got[0] != "调用参数" || got[1] != "主模型" {
		t.Fatalf("变更字段不符: %v", got)
	}
	// nil 与空切片视为相同
	c := sampleVersion()
	c.Variables = append([]domain.VariableDef{}, c.Variables...)
	if !SameContent(&a, &c) {
		t.Fatal("等价内容应判为相同")
	}
}

func TestEmbeddingVersionDropsPromptFields(t *testing.T) {
	repo := &fakeSceneRepo{scene: &domain.Scene{TaskType: domain.SceneTaskEmbedding}}
	u := NewSceneUsecase(repo, noopInv{})
	in := VersionInput{ModelID: 1, Messages: []domain.PromptMessage{{Role: "user", Content: "x"}}, Params: map[string]any{"temperature": 1}}
	if _, err := u.CreateVersion(context.Background(), 1, in); err != nil {
		t.Fatalf("嵌入场景无需提示词模板: %v", err)
	}
	c := repo.created
	if len(c.Messages) != 0 || len(c.Variables) != 0 || len(c.Params) != 0 || c.Messages == nil {
		t.Fatalf("嵌入版本应清空模板/变量/参数（且为非 nil 空值）: %+v", c)
	}
}

func TestChatVersionRequiresTemplate(t *testing.T) {
	u := NewSceneUsecase(&fakeSceneRepo{scene: &domain.Scene{TaskType: domain.SceneTaskChat}}, noopInv{})
	_, err := u.CreateVersion(context.Background(), 1, VersionInput{ModelID: 1})
	if ae := apperr.As(err); err == nil || ae.Status != 400 {
		t.Fatalf("推理场景缺模板应 400: %v", err)
	}
}

func TestUpdateSceneTaskTypeImmutable(t *testing.T) {
	u := NewSceneUsecase(&fakeSceneRepo{scene: &domain.Scene{Code: "abc", TaskType: domain.SceneTaskChat}}, noopInv{})
	_, err := u.Update(context.Background(), 1, "", "n", "", domain.SceneTaskEmbedding)
	if ae := apperr.As(err); err == nil || ae.Status != 400 {
		t.Fatalf("修改场景类型应 400: %v", err)
	}
}

func TestCreateSceneInvalidTaskType(t *testing.T) {
	u := NewSceneUsecase(&fakeSceneRepo{}, noopInv{})
	_, err := u.Create(context.Background(), "", "n", "", "image")
	if ae := apperr.As(err); err == nil || ae.Status != 400 {
		t.Fatalf("非法类型应 400: %v", err)
	}
}

func TestUpdateVersionInPlace(t *testing.T) {
	base := sampleVersion()
	repo := &fakeSceneRepo{scene: &domain.Scene{}, version: &base}
	u := NewSceneUsecase(repo, noopInv{})
	in := sampleInput()
	in.RetryTimes = 2
	if _, err := u.UpdateVersion(context.Background(), 1, base.ID, in); err != nil {
		t.Fatalf("修改应成功: %v", err)
	}
	if repo.created != nil {
		t.Fatal("修改不应生成新版本")
	}
	if repo.updated == nil || repo.updated.RetryTimes != 2 {
		t.Fatal("版本未原地更新")
	}
}

func TestUpdateVersionArchivedRejected(t *testing.T) {
	base := sampleVersion()
	base.Status = domain.VersionArchived
	repo := &fakeSceneRepo{scene: &domain.Scene{}, version: &base}
	u := NewSceneUsecase(repo, noopInv{})
	if _, err := u.UpdateVersion(context.Background(), 1, base.ID, sampleInput()); err == nil {
		t.Fatal("已归档版本不应可修改")
	}
}
