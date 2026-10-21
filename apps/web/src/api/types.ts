import type { components } from './schema'

type S = components['schemas']
// swag 生成的字段全为可选；后端响应字段实际总会返回，这里收紧为必填，可空字段单独声明。
type Req<T> = { [K in keyof T]-?: T[K] }

export type PromptMessage = Req<S['domain.PromptMessage']>
export type VariableDef = {
  name: string
  required?: boolean
  default?: string
  description?: string
}

export type Workspace = Req<S['http.WorkspaceDTO']>
export type Setting = Req<S['http.SettingDTO']>
export type SettingsResponse = Omit<Req<S['http.SettingsResponse']>, 'items'> & { items: Setting[] }
export type Provider = Req<S['http.ProviderDTO']>
export type Model = Req<S['http.ModelDTO']>
export type ApiKey = Omit<Req<S['http.ApiKeyDTO']>, 'expireAt' | 'lastUsedAt'> & {
  expireAt: string | null
  lastUsedAt: string | null
}
export type ApiKeyDetail = ApiKey & { key: string }
export type Scene = Omit<
  Req<S['http.SceneDTO']>,
  'activeVersionId' | 'activatedAt'
> & { activeVersionId: number | null; activatedAt: string | null }
export type SceneVersion = Omit<
  Req<S['http.SceneVersionDTO']>,
  'fallbackModelId' | 'variableDefs' | 'promptTemplate'
> & {
  fallbackModelId: number | null
  variableDefs: VariableDef[]
  promptTemplate: PromptMessage[]
}
export type SceneActivation = Omit<Req<S['http.SceneActivationDTO']>, 'fromVersionId'> & { fromVersionId: number | null }
type VersionDiff = Req<S['admin.VersionDiff']>
export type VersionCompare = { a: SceneVersion; b: SceneVersion; diffs: VersionDiff[] }
export type CallLogItem = Req<S['http.CallLogItemDTO']>
export type CallLogDetail = Req<S['http.CallLogDetailDTO']>
export type CallLogPage = { total: number; page: number; pageSize: number; items: CallLogItem[] }
export type UsagePoint = Req<S['http.UsagePointDTO']>
export type UsageRank = Req<S['http.UsageRankDTO']>

export type SceneVersionInput = {
  promptTemplate: PromptMessage[]
  variableDefs: VariableDef[]
  params: Record<string, unknown>
  modelId: number
  fallbackModelId?: number | null
  timeoutMs: number
  retryTimes: number
  remark?: string
  /** 乐观锁：编辑时所见的最新版本 ID（0 = 尚无版本），不一致时后端返回 409 */
  expectedLatestVersionId?: number
}

export type CallLogQuery = {
  from?: string
  to?: string
  sceneCode?: string
  versionId?: number
  modelId?: number
  status?: string
  entryType?: string
  apiKeyId?: number
  traceId?: string
  bizId?: string
  page?: number
  pageSize?: number
}
