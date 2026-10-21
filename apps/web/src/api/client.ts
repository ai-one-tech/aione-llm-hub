import { http } from './http'
import type {
  ApiKey,
  ApiKeyDetail,
  CallLogDetail,
  CallLogPage,
  CallLogQuery,
  Model,
  Provider,
  Scene,
  SceneActivation,
  SceneVersion,
  SceneVersionInput,
  SettingsResponse,
  UsagePoint,
  UsageRank,
  VersionCompare,
  Workspace,
} from './types'

const get = async <T>(url: string, params?: object) => (await http.get<T>(url, { params })).data
const post = async <T>(url: string, body?: unknown) => (await http.post<T>(url, body)).data
const put = async <T>(url: string, body?: unknown) => (await http.put<T>(url, body)).data
const del = async (url: string) => {
  await http.delete(url)
}

const A = '/api/admin'

export const authApi = {
  login: (username: string, password: string) =>
    post<{ username: string }>(`${A}/auth/login`, { username, password }),
  logout: () => post<void>(`${A}/auth/logout`),
  me: () => get<{ username: string }>(`${A}/auth/me`),
}

export const settingsApi = {
  list: () => get<SettingsResponse>(`${A}/settings`),
  update: (values: Record<string, string>) => put<SettingsResponse>(`${A}/settings`, { values }),
}

export const workspaceApi = {
  list: () => get<Workspace[]>(`${A}/workspaces`),
  create: (code: string, name: string) => post<Workspace>(`${A}/workspaces`, { code, name }),
  update: (id: number, name: string) => put<Workspace>(`${A}/workspaces/${id}`, { name }),
  remove: (id: number) => del(`${A}/workspaces/${id}`),
}

export const providerApi = {
  list: () => get<Provider[]>(`${A}/providers`),
  create: (b: { name: string; type: string; baseUrl: string; credential?: string }) =>
    post<Provider>(`${A}/providers`, b),
  update: (id: number, b: { name: string; baseUrl: string; credential?: string }) =>
    put<Provider>(`${A}/providers/${id}`, b),
  setStatus: (id: number, status: string) => put<void>(`${A}/providers/${id}/status`, { status }),
  remove: (id: number) => del(`${A}/providers/${id}`),
  syncModels: (id: number) =>
    post<{ added: number; existing: number }>(`${A}/providers/${id}/sync-models`),
}

export const modelApi = {
  list: (providerId?: number) => get<Model[]>(`${A}/models`, { providerId }),
  create: (b: { providerId: number; name: string; modelId: string; contextLength?: number; capabilities?: string[] }) =>
    post<Model>(`${A}/models`, b),
  update: (id: number, b: { name: string; contextLength?: number; capabilities?: string[] }) =>
    put<Model>(`${A}/models/${id}`, b),
  setStatus: (id: number, status: string) => put<void>(`${A}/models/${id}/status`, { status }),
  remove: (id: number) => del(`${A}/models/${id}`),
  test: (id: number) =>
    post<{ ok: boolean; latencyMs: number; message?: string }>(`${A}/models/${id}/test`),
}

export const sceneApi = {
  list: () => get<Scene[]>(`${A}/scenes`),
  get: (id: number) => get<Scene>(`${A}/scenes/${id}`),
  create: (b: { sceneCode?: string; name: string; description?: string }) => post<Scene>(`${A}/scenes`, b),
  update: (id: number, b: { name: string; description?: string }) => put<Scene>(`${A}/scenes/${id}`, b),
  remove: (id: number) => del(`${A}/scenes/${id}`),
  versions: (id: number) => get<SceneVersion[]>(`${A}/scenes/${id}/versions`),
  createVersion: (id: number, b: SceneVersionInput) => post<SceneVersion>(`${A}/scenes/${id}/versions`, b),
  updateVersion: (id: number, vid: number, b: SceneVersionInput) => put<SceneVersion>(`${A}/scenes/${id}/versions/${vid}`, b),
  activations: (id: number) => get<SceneActivation[]>(`${A}/scenes/${id}/activations`),
  activate: (id: number, vid: number) => post<void>(`${A}/scenes/${id}/versions/${vid}/activate`),
  archive: (id: number, vid: number) => post<void>(`${A}/scenes/${id}/versions/${vid}/archive`),
  compare: (id: number, a: number, b: number) =>
    get<VersionCompare>(`${A}/scenes/${id}/versions/compare`, { a, b }),
}

export const apiKeyApi = {
  list: () => get<ApiKey[]>(`${A}/api-keys`),
  detail: (id: number) => get<ApiKeyDetail>(`${A}/api-keys/${id}`),
  create: (b: { name: string; expireAt?: string | null; sceneWhitelist?: string[] }) =>
    post<ApiKeyDetail>(`${A}/api-keys`, b),
  update: (id: number, b: { name: string; expireAt?: string | null; sceneWhitelist?: string[] }) =>
    put<ApiKey>(`${A}/api-keys/${id}`, b),
  setStatus: (id: number, status: string) => put<void>(`${A}/api-keys/${id}/status`, { status }),
  remove: (id: number) => del(`${A}/api-keys/${id}`),
}

export const callLogApi = {
  search: (q: CallLogQuery) => get<CallLogPage>(`${A}/call-logs`, q),
  get: (id: number) => get<CallLogDetail>(`${A}/call-logs/${id}`),
}

export const usageApi = {
  trend: (p: { from?: string; to?: string; sceneId?: number }) => get<UsagePoint[]>(`${A}/usage/trend`, p),
  rank: (p: { by: string; from?: string; to?: string; limit?: number }) =>
    get<UsageRank[]>(`${A}/usage/rank`, p),
}
