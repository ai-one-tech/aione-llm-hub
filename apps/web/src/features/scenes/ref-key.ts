import type { SceneModelRef } from '@/api/client'

export const refKey = (r: SceneModelRef) => `${r.type}|${r.baseUrl}|${r.modelId}`
