package admin

import (
	"context"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

// scenePublisher 将评测候选发布为 Scene 新版本，复用 SceneUsecase 的校验与缓存失效。
type scenePublisher struct{ uc *SceneUsecase }

// NewSceneVersionPublisher 适配 SceneUsecase 为评测发布端口。
func NewSceneVersionPublisher(uc *SceneUsecase) port.SceneVersionPublisher {
	return scenePublisher{uc: uc}
}

func (p scenePublisher) Publish(ctx context.Context, sceneID int64, cfg domain.CandidateConfig, remark string) (*domain.SceneVersion, error) {
	return p.uc.CreateVersion(ctx, sceneID, VersionInput{
		Messages: cfg.Messages, Variables: cfg.Variables, Params: cfg.Params, ModelID: cfg.ModelID,
		FallbackModelID: cfg.FallbackModelID, TimeoutMS: cfg.TimeoutMS, RetryTimes: cfg.RetryTimes, Remark: remark,
	})
}

func (p scenePublisher) Activate(ctx context.Context, sceneID, versionID int64) error {
	return p.uc.Activate(ctx, sceneID, versionID)
}
