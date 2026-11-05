package admin

import (
	"context"
	"testing"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

type xferProviders struct{ port.ProviderRepository }

func (xferProviders) List(context.Context) ([]domain.Provider, error) {
	return []domain.Provider{{ID: 1, Type: "openai_compatible", BaseURL: "https://a.com/v1"}}, nil
}

type xferModels struct{ port.ModelRepository }

func (xferModels) List(context.Context, *int64) ([]domain.Model, error) {
	return []domain.Model{{ID: 7, ProviderID: 1, ModelID: "gpt-x"}}, nil
}

type xferScenes struct {
	fakeSceneRepo
	existing []domain.Scene
}

func (x *xferScenes) List(context.Context) ([]domain.Scene, error) { return x.existing, nil }

func xferData(ref ModelRef, code string) *SceneTransferData {
	return &SceneTransferData{Version: SceneTransferVersion, Scenes: []SceneTransferItem{{
		Code: code, Name: "n", TaskType: domain.SceneTaskEmbedding,
		Versions: []SceneTransferVer{{VersionNo: 1, Model: ref}},
	}}}
}

func TestImportUnresolvedAndExisting(t *testing.T) {
	repo := &xferScenes{existing: []domain.Scene{{Code: "dup"}}}
	u := NewSceneUsecase(repo, noopInv{})
	u.SetModelResolver(xferProviders{}, xferModels{})
	ctx := context.Background()

	// 编码已存在：忽略，不报缺失模型
	res, err := u.Import(ctx, xferData(ModelRef{Type: "anthropic", BaseURL: "https://none", ModelID: "m"}, "dup"))
	if err != nil || len(res.Skipped) != 1 || len(res.Unresolved) != 0 {
		t.Fatalf("existing: res=%+v err=%v", res, err)
	}
	// 模型找不到：返回 unresolved 且不导入
	res, err = u.Import(ctx, xferData(ModelRef{Type: "anthropic", BaseURL: "https://none/", ModelID: "m"}, "new1"))
	if err != nil || len(res.Unresolved) != 1 || len(res.Imported) != 0 || repo.created != nil {
		t.Fatalf("unresolved: res=%+v err=%v", res, err)
	}
	// 指定替代后可导入
	d := xferData(ModelRef{Type: "anthropic", BaseURL: "https://none", ModelID: "m"}, "new1")
	d.ModelMappings = []ModelMapping{{ModelRef: ModelRef{Type: "anthropic", BaseURL: "https://none", ModelID: "m"}, TargetModelID: 7}}
	if _, err = u.Import(ctx, d); err != nil {
		t.Fatal(err)
	}
}

func (x *xferScenes) Create(_ context.Context, s *domain.Scene) (*domain.Scene, error) {
	s.ID = 1
	return s, nil
}
