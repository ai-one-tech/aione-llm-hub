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
}

func (f *fakeSceneRepo) List(context.Context) ([]domain.Scene, error)       { return nil, nil }
func (f *fakeSceneRepo) Get(context.Context, int64) (*domain.Scene, error)  { return f.scene, nil }
func (f *fakeSceneRepo) Create(context.Context, *domain.Scene) (*domain.Scene, error) {
	return nil, nil
}
func (f *fakeSceneRepo) Update(context.Context, int64, string, string) (*domain.Scene, error) {
	return nil, nil
}
func (f *fakeSceneRepo) Delete(context.Context, int64) error { return nil }
func (f *fakeSceneRepo) CreateVersion(context.Context, int64, *domain.SceneVersion) (*domain.SceneVersion, error) {
	return nil, nil
}
func (f *fakeSceneRepo) ListVersions(context.Context, int64) ([]domain.SceneVersion, error) {
	return nil, nil
}
func (f *fakeSceneRepo) GetVersion(context.Context, int64, int64) (*domain.SceneVersion, error) {
	return f.version, nil
}
func (f *fakeSceneRepo) ArchiveVersion(context.Context, int64, int64) error { return nil }
func (f *fakeSceneRepo) Activate(context.Context, int64, int64, string) error { return nil }
func (f *fakeSceneRepo) LoadRuntime(context.Context, int64, string) (*domain.SceneRuntime, error) {
	return nil, nil
}
func (f *fakeSceneRepo) ListCodes(context.Context, int64) ([]string, error) { return nil, nil }
func (f *fakeSceneRepo) ModelUsable(context.Context, int64) (bool, error)   { return true, nil }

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
