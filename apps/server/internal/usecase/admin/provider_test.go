package admin

import (
	"context"
	"testing"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
)

type fakeModels struct {
	referenced bool
	deleted    bool
}

func (f *fakeModels) List(context.Context, *int64) ([]domain.Model, error) { return nil, nil }
func (f *fakeModels) Get(context.Context, int64) (*domain.Model, error)    { return nil, nil }
func (f *fakeModels) Create(context.Context, *domain.Model) (*domain.Model, error) {
	return nil, nil
}
func (f *fakeModels) Update(context.Context, int64, string, int32, []string, map[string]any) (*domain.Model, error) {
	return nil, nil
}
func (f *fakeModels) SetStatus(context.Context, int64, string) error        { return nil }
func (f *fakeModels) Delete(context.Context, int64) error                   { f.deleted = true; return nil }
func (f *fakeModels) SetStatusBatch(context.Context, []int64, string) error { return nil }
func (f *fakeModels) ActiveSceneUsage(context.Context, []int64) ([]domain.ModelSceneUsage, error) {
	return nil, nil
}
func (f *fakeModels) IsReferenced(context.Context, int64) (bool, error) {
	return f.referenced, nil
}

func TestDeleteReferencedModelConflict(t *testing.T) {
	fm := &fakeModels{referenced: true}
	u := NewProviderUsecase(nil, fm, nil)
	err := u.DeleteModel(context.Background(), 1)
	if ae := apperr.As(err); ae.Status != 409 || fm.deleted {
		t.Fatalf("被引用模型应返回 409 且不删除: %v", err)
	}
	fm.referenced = false
	if err := u.DeleteModel(context.Background(), 1); err != nil || !fm.deleted {
		t.Fatalf("未引用应可删除: %v", err)
	}
}

func TestCreateProviderInvalidType(t *testing.T) {
	u := NewProviderUsecase(nil, nil, nil)
	_, err := u.CreateProvider(context.Background(), "x", "bad", "https://a.b", "")
	if apperr.As(err).Status != 400 {
		t.Fatalf("非法类型应 400: %v", err)
	}
}
