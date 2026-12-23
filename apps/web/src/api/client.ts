import { http } from './http'
import type {
  AdminUser,
  ApiKey,
  ApiKeyDetail,
  McpToken,
  McpTokenCreated,
  CallLogDetail,
  AuditLog,
  AuditLogPage,
  AuditLogQuery,
  CallLogPage,
  CallLogQuery,
  EvalComparePage,
  EvalDataset,
  EvalEstimate,
  EvalFromLogsInput,
  EvalFromLogsResult,
  EvalImportResult,
  EvalItem,
  EvalItemPage,
  EvalPublishResult,
  EvalReport,
  EvalResult,
  EvalTask,
  EvalTaskInput,
  EvalTaskPage,
  InvitationPreview,
  Invitation,
  InviteResult,
  MemberRole,
  Model,
  ModelPricing,
  PlaygroundMessageInput,
  PlaygroundSession,
  PlaygroundSessionDetail,
  PlaygroundSessionPage,
  PlaygroundSessionSync,
  Provider,
  Scene,
  SceneActivation,
  SceneTaskType,
  SceneVersion,
  SceneVersionInput,
  SettingsResponse,
  SqlExecResult,
  SetupDatabaseInput,
  SetupInitializeInput,
  SetupStatus,
  SetupTestResult,
  UsagePoint,
  UsageRank,
  Realtime,
  VersionCompare,
  Workspace,
  WorkspaceMembers,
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
    post<{ username: string; isSuper: boolean }>(`${A}/auth/login`, { username, password }),
  logout: () => post<void>(`${A}/auth/logout`),
  me: () =>
    get<{ username: string; isSuper: boolean; userId?: string; email?: string; expiresAt?: string }>(`${A}/auth/me`),
  changePassword: (oldPassword: string, newPassword: string) =>
    put<void>(`${A}/auth/password`, { oldPassword, newPassword }),
  sendRegisterCode: (email: string) => post<void>(`${A}/auth/register/send-code`, { email }),
  // 老用户：isNewUser=false 且会话已建立；新用户：返回 registerToken
  verifyRegisterCode: (email: string, code: string) =>
    post<{ isNewUser: boolean; me?: { username: string; isSuper: boolean }; registerToken?: string }>(
      `${A}/auth/register/verify-code`,
      { email, code }
    ),
  completeRegistration: (registerToken: string, username: string, password: string) =>
    post<{ username: string; isSuper: boolean }>(`${A}/auth/register/complete`, { registerToken, username, password }),
}

// 首次安装向导接口：无需会话；配置了安装令牌时经 X-Setup-Token 头传递。
const setupHeaders = (token?: string) => (token ? { 'X-Setup-Token': token } : undefined)

export const setupApi = {
  status: () => get<SetupStatus>('/api/setup/status'),
  testDatabase: async (input: SetupDatabaseInput, token?: string) =>
    (await http.post<SetupTestResult>('/api/setup/test-database', input, { headers: setupHeaders(token) })).data,
  initialize: async (input: SetupInitializeInput, token?: string) =>
    (await http.post<SetupStatus>('/api/setup/initialize', input, { headers: setupHeaders(token) })).data,
}

export const versionApi = {
  get: () => get<{ version: string; commit: string; buildTime: string }>('/api/version'),
}

export const settingsApi = {
  list: () => get<SettingsResponse>(`${A}/settings`),
  update: (values: Record<string, string>) => put<SettingsResponse>(`${A}/settings`, { values }),
}

export const sqlApi = {
  exec: async (sql: string, signal?: AbortSignal) =>
    (await http.post<SqlExecResult>(`${A}/sql/exec`, { sql }, { signal })).data,
}

export const userApi = {
  list: () => get<AdminUser[]>(`${A}/users`),
  create: (b: { username: string; displayName: string; password: string }) =>
    post<AdminUser>(`${A}/users`, b),
  update: (id: number, displayName: string) => put<AdminUser>(`${A}/users/${id}`, { displayName }),
  resetPassword: (id: number, password: string) => put<void>(`${A}/users/${id}/password`, { password }),
  setStatus: (id: number, status: string) => put<void>(`${A}/users/${id}/status`, { status }),
  setWorkspaces: (id: number, workspaceIds: number[]) =>
    put<void>(`${A}/users/${id}/workspaces`, { workspaceIds }),
  remove: (id: number) => del(`${A}/users/${id}`),
}

export const workspaceApi = {
  list: () => get<Workspace[]>(`${A}/workspaces`),
  create: (code: string, name: string) => post<Workspace>(`${A}/workspaces`, { code, name }),
  update: (id: number, name: string) => put<Workspace>(`${A}/workspaces/${id}`, { name }),
  setMembers: (id: number, userIds: number[]) =>
    put<void>(`${A}/workspaces/${id}/members`, { userIds }),
  remove: (id: number) => del(`${A}/workspaces/${id}`),
  members: (id: number) => get<WorkspaceMembers>(`${A}/workspaces/${id}/members`),
  setMemberRole: (id: number, userId: number, role: MemberRole) =>
    put<void>(`${A}/workspaces/${id}/members/${userId}/role`, { role }),
  removeMember: (id: number, userId: number) => del(`${A}/workspaces/${id}/members/${userId}`),
  invitations: (id: number) => get<Invitation[]>(`${A}/workspaces/${id}/invitations`),
  invite: (id: number, email: string, role: MemberRole) =>
    post<InviteResult>(`${A}/workspaces/${id}/invitations`, { email, role, baseUrl: window.location.origin }),
  resendInvitation: (id: number, invId: number) =>
    post<InviteResult>(`${A}/workspaces/${id}/invitations/${invId}/resend`, { baseUrl: window.location.origin }),
  revokeInvitation: (id: number, invId: number) => del(`${A}/workspaces/${id}/invitations/${invId}`),
}

// 邀请落地：预览与注册为公开接口，接受邀请需登录会话。
export const invitationApi = {
  preview: (token: string) => get<InvitationPreview>(`/api/public/invitations/${token}`),
  register: (token: string, b: { username: string; displayName: string; password: string }) =>
    post<{ username: string; isSuper: boolean }>(`/api/public/invitations/${token}/register`, b),
  accept: (token: string) => post<{ workspaceId: number }>(`${A}/invitations/${token}/accept`),
}

export type ProviderTransfer = {
  version: number
  providers: {
    name: string
    type: string
    baseUrl: string
    credential: string
    status: string
    models: { name: string; modelId: string; contextLength: number; capabilities: string[]; status: string }[]
  }[]
}

export const providerApi = {
  list: () => get<Provider[]>(`${A}/providers`),
  exportProviders: (ids: number[]) => post<ProviderTransfer>(`${A}/providers/export`, { ids }),
  importProviders: (data: unknown) =>
    post<{ providers: number; models: number }>(`${A}/providers/import`, data),
  create: (b: { name: string; type: string; baseUrl: string; credential?: string }) =>
    post<Provider>(`${A}/providers`, b),
  update: (id: number, b: { name: string; baseUrl: string; credential?: string }) =>
    put<Provider>(`${A}/providers/${id}`, b),
  setStatus: (id: number, status: string) => put<void>(`${A}/providers/${id}/status`, { status }),
  credential: (id: number) => get<{ credential: string }>(`${A}/providers/${id}/credential`),
  remove: (id: number) => del(`${A}/providers/${id}`),
  syncModels: (id: number) =>
    post<{ added: number; existing: number }>(`${A}/providers/${id}/sync-models`),
}

export type ModelSceneUsage = { modelId: number; sceneId: number; versionId: number; taskType: string; sceneCode: string; sceneName: string; versionNo: number; fallback: boolean }

export const modelApi = {
  list: (providerId?: number) => get<Model[]>(`${A}/models`, { providerId }),
  create: (b: { providerId: number; name: string; modelId: string; contextLength?: number; capabilities?: string[]; defaultParams?: Record<string, unknown>; pricing?: ModelPricing }) =>
    post<Model>(`${A}/models`, b),
  update: (id: number, b: { name: string; contextLength?: number; capabilities?: string[]; defaultParams?: Record<string, unknown>; pricing?: ModelPricing }) =>
    put<Model>(`${A}/models/${id}`, b),
  setStatus: (id: number, status: string) => put<void>(`${A}/models/${id}/status`, { status }),
  setStatusBatch: (ids: number[], status: string) => put<void>(`${A}/models/status`, { ids, status }),
  sceneUsage: (ids: number[]) => post<ModelSceneUsage[]>(`${A}/models/scene-usage`, { ids }),
  remove: (id: number) => del(`${A}/models/${id}`),
  test: (id: number) =>
    post<{ ok: boolean; latencyMs: number; message?: string }>(`${A}/models/${id}/test`),
}

export type SceneModelRef = { type: string; baseUrl: string; modelId: string }
export type SceneTransfer = { version: number; scenes: unknown[]; modelMappings?: (SceneModelRef & { targetModelId: number })[] }
export type SceneImportResult = {
  imported: string[]
  skipped: { sceneCode: string; name: string; reason: string }[]
  unresolved: SceneModelRef[]
}

export type SceneExcelRow = { row: number; sceneCode: string; name: string; status: 'ok' | 'skip' | 'error' | 'imported' | 'failed'; reason?: string }
export type SceneExcelReport = { rows: SceneExcelRow[]; unresolved: SceneModelRef[]; ok: number; skipped: number; errors: number; imported: number }

// blob 响应的错误体也是 blob，先还原成 JSON 以便统一提取错误信息。
async function blobCall(fn: () => Promise<Blob>): Promise<Blob> {
  try {
    return await fn()
  } catch (e) {
    const r = (e as { response?: { data?: unknown } }).response
    if (r?.data instanceof Blob) {
      try { r.data = JSON.parse(await r.data.text()) } catch { /* 保留原样 */ }
    }
    throw e
  }
}

const sceneExcelForm = (file: File, mappings?: SceneTransfer['modelMappings']) => {
  const fd = new FormData()
  fd.append('file', file)
  if (mappings?.length) fd.append('mappings', JSON.stringify(mappings))
  return fd
}

export const sceneApi = {
  excelTemplate: () => blobCall(async () => (await http.get<Blob>(`${A}/scenes/excel-template`, { responseType: 'blob' })).data),
  exportExcel: (ids: number[]) =>
    blobCall(async () => (await http.post<Blob>(`${A}/scenes/export-excel`, { ids }, { responseType: 'blob' })).data),
  previewExcel: async (file: File, mappings?: SceneTransfer['modelMappings']) =>
    (await http.post<SceneExcelReport>(`${A}/scenes/import-excel/preview`, sceneExcelForm(file, mappings))).data,
  importExcel: async (file: File, mappings?: SceneTransfer['modelMappings']) =>
    (await http.post<SceneExcelReport>(`${A}/scenes/import-excel`, sceneExcelForm(file, mappings))).data,
  exportScenes: (ids: number[]) => post<SceneTransfer>(`${A}/scenes/export`, { ids }),
  importScenes: (data: SceneTransfer) => post<SceneImportResult>(`${A}/scenes/import`, data),
  list: () => get<Scene[]>(`${A}/scenes`),
  get: (id: number) => get<Scene>(`${A}/scenes/${id}`),
  create: (b: { sceneCode?: string; name: string; description?: string; taskType?: SceneTaskType }) => post<Scene>(`${A}/scenes`, b),
  update: (id: number, b: { sceneCode?: string; name: string; description?: string }) => put<Scene>(`${A}/scenes/${id}`, b),
  copy: (id: number) => post<Scene>(`${A}/scenes/${id}/copy`),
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

export const mcpTokenApi = {
  list: () => get<McpToken[]>(`${A}/mcp-tokens`),
  create: (b: { name: string; expireAt?: string | null }) => post<McpTokenCreated>(`${A}/mcp-tokens`, b),
  reveal: (id: number) => get<{ token: string }>(`${A}/mcp-tokens/${id}/token`),
  setStatus: (id: number, status: string) => put<void>(`${A}/mcp-tokens/${id}/status`, { status }),
  remove: (id: number) => del(`${A}/mcp-tokens/${id}`),
}

export const callLogApi = {
  search: (q: CallLogQuery) => get<CallLogPage>(`${A}/call-logs`, q),
  get: (id: number) => get<CallLogDetail>(`${A}/call-logs/${id}`),
}

export const auditApi = {
  list: (q: AuditLogQuery) => get<AuditLogPage>(`${A}/audit-logs`, q),
  get: (id: number) => get<AuditLog>(`${A}/audit-logs/${id}`),
}

export const playgroundApi = {
  list: (page = 1, pageSize = 50) => get<PlaygroundSessionPage>(`${A}/playground/sessions`, { page, pageSize }),
  get: (id: number) => get<PlaygroundSessionDetail>(`${A}/playground/sessions/${id}`),
  create: (b: PlaygroundSessionSync & { title: string }) => post<PlaygroundSession>(`${A}/playground/sessions`, b),
  rename: (id: number, title: string) => put<PlaygroundSession>(`${A}/playground/sessions/${id}`, { title }),
  remove: (id: number) => del(`${A}/playground/sessions/${id}`),
  append: (id: number, b: PlaygroundSessionSync & { messages: PlaygroundMessageInput[] }) =>
    post<PlaygroundSessionDetail>(`${A}/playground/sessions/${id}/messages`, b),
}

export const usageApi = {
  trend: (p: { from?: string; to?: string; sceneId?: number }) => get<UsagePoint[]>(`${A}/usage/trend`, p),
  rank: (p: { by: string; from?: string; to?: string; limit?: number; sort?: 'token' | 'cost' }) =>
    get<UsageRank[]>(`${A}/usage/rank`, p),
  realtime: () => get<Realtime>(`${A}/usage/realtime`),
}

export const evalDatasetApi = {
  list: (sceneId?: number) => get<EvalDataset[]>(`${A}/eval-datasets`, { sceneId }),
  get: (id: number) => get<EvalDataset>(`${A}/eval-datasets/${id}`),
  create: (b: { sceneId: number; name: string; description?: string }) => post<EvalDataset>(`${A}/eval-datasets`, b),
  update: (id: number, b: { name: string; description?: string }) => put<EvalDataset>(`${A}/eval-datasets/${id}`, b),
  remove: (id: number) => del(`${A}/eval-datasets/${id}`),
  items: (id: number, page: number, pageSize: number) =>
    get<EvalItemPage>(`${A}/eval-datasets/${id}/items`, { page, pageSize }),
  addItem: (id: number, b: { input: Record<string, unknown>; expectedOutput?: unknown; tags?: string[] }) =>
    post<EvalFromLogsResult>(`${A}/eval-datasets/${id}/items`, b),
  updateItem: (id: number, itemId: number, b: { input: Record<string, unknown>; expectedOutput?: unknown; tags?: string[] }) =>
    put<EvalItem>(`${A}/eval-datasets/${id}/items/${itemId}`, b),
  removeItem: (id: number, itemId: number) => del(`${A}/eval-datasets/${id}/items/${itemId}`),
  fromLogs: (id: number, b: EvalFromLogsInput) => post<EvalFromLogsResult>(`${A}/eval-datasets/${id}/items/from-logs`, b),
  template: async (id: number) =>
    (await http.get<Blob>(`${A}/eval-datasets/${id}/template`, { responseType: 'blob' })).data,
  importExcel: async (id: number, file: File) => {
    const fd = new FormData()
    fd.append('file', file)
    return (await http.post<EvalImportResult>(`${A}/eval-datasets/${id}/import`, fd)).data
  },
}

export const evalTaskApi = {
  list: (p: { datasetId?: number; page?: number; pageSize?: number }) => get<EvalTaskPage>(`${A}/eval-tasks`, p),
  get: (id: number) => get<EvalTask>(`${A}/eval-tasks/${id}`),
  estimate: (b: EvalTaskInput) => post<EvalEstimate>(`${A}/eval-tasks/estimate`, b),
  create: (b: EvalTaskInput) => post<EvalTask>(`${A}/eval-tasks`, b),
  start: (id: number) => post<EvalTask>(`${A}/eval-tasks/${id}/start`),
  cancel: (id: number) => post<EvalTask>(`${A}/eval-tasks/${id}/cancel`),
  remove: (id: number) => del(`${A}/eval-tasks/${id}`),
  report: (id: number) => get<EvalReport>(`${A}/eval-tasks/${id}/report`),
  results: (id: number, p: { filter?: string; page?: number; pageSize?: number }) =>
    get<EvalComparePage>(`${A}/eval-tasks/${id}/results`, p),
  score: (id: number, resultId: number, b: { score: number | null; note?: string }) =>
    put<EvalResult>(`${A}/eval-tasks/${id}/results/${resultId}/score`, b),
  publish: (id: number, candidateId: number, activate: boolean) =>
    post<EvalPublishResult>(`${A}/eval-tasks/${id}/candidates/${candidateId}/publish`, { activate }),
}
