import type { Scene } from '@/api/types'

// 场景「当前生效版本」是否使用该模型（主模型或降级模型），与后端 scene-usage 口径一致。
export const sceneUsesModel = (s: Scene, modelId: number) =>
  s.activeModelId === modelId || s.activeFallbackModelId === modelId
