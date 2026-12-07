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
	cur        domain.Model    // Get 返回的当前模型
	gotPricing *domain.Pricing // 最近一次 Update 收到的单价
}

func (f *fakeModels) List(context.Context, *int64) ([]domain.Model, error) { return nil, nil }
func (f *fakeModels) Get(context.Context, int64) (*domain.Model, error)    { m := f.cur; return &m, nil }
func (f *fakeModels) Create(context.Context, *domain.Model) (*domain.Model, error) {
	return nil, nil
}
func (f *fakeModels) Update(_ context.Context, _ int64, _ string, _ int32, _ []string, _ map[string]any, p domain.Pricing) (*domain.Model, error) {
	f.gotPricing = &p
	return &domain.Model{Pricing: p}, nil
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

func TestUpdateModelPricing(t *testing.T) {
	hit := 1.5
	fm := &fakeModels{cur: domain.Model{Pricing: domain.Pricing{Input: 2, Output: 8}}}
	u := NewProviderUsecase(nil, fm, func() {})
	ctx := context.Background()

	// 省略 pricing：保持原单价
	if _, err := u.UpdateModel(ctx, 1, "m", 0, nil, nil, nil); err != nil || fm.gotPricing.Input != 2 || fm.gotPricing.Output != 8 {
		t.Fatalf("省略 pricing 应保持原值: %v %+v", err, fm.gotPricing)
	}
	// 显式设置含缓存价
	if _, err := u.UpdateModel(ctx, 1, "m", 0, nil, nil, &domain.Pricing{Input: 12, Output: 36, CacheHit: &hit}); err != nil ||
		fm.gotPricing.CacheHit == nil || *fm.gotPricing.CacheHit != 1.5 || fm.gotPricing.CacheWrite != nil {
		t.Fatalf("单价应原样保存: %v %+v", err, fm.gotPricing)
	}
	// 非法单价
	fm.gotPricing = nil
	for _, bad := range []domain.Pricing{{Input: -1}, {Output: 1_000_001}, {Input: 1.23456}} {
		bad := bad
		if _, err := u.UpdateModel(ctx, 1, "m", 0, nil, nil, &bad); apperr.As(err).Status != 400 || fm.gotPricing != nil {
			t.Fatalf("非法单价应 400 且不保存: %+v %v", bad, err)
		}
	}
	neg := -0.5
	if _, err := u.UpdateModel(ctx, 1, "m", 0, nil, nil, &domain.Pricing{CacheWrite: &neg}); apperr.As(err).Status != 400 {
		t.Fatalf("缓存单价为负应 400: %v", err)
	}
}
