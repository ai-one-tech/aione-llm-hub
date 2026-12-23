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

export type WorkspaceRef = Req<S['http.WorkspaceRef']>
export type MemberRef = Req<S['http.MemberRef']>
export type WorkspaceRole = 'super' | 'admin' | 'member'
export type Workspace = Omit<Req<S['http.WorkspaceDTO']>, 'members' | 'role'> & {
  members: MemberRef[]
  role: WorkspaceRole // 当前登录人在该空间的角色
}
export type AdminUser = Omit<Req<S['http.UserDTO']>, 'lastLoginAt' | 'workspaces' | 'email'> & {
  email: string
  lastLoginAt: string | null
  workspaces: WorkspaceRef[]
}
export type Setting = Req<S['http.SettingDTO']>
export type SettingsResponse = Omit<Req<S['http.SettingsResponse']>, 'items'> & { items: Setting[] }
export type Provider = Req<S['http.ProviderDTO']>
/** 模型单价（元 / 百万 token）；缓存两项为 null 表示同输入价 */
export type ModelPricing = { input: number; output: number; cacheHit: number | null; cacheWrite: number | null }
export type Model = Omit<Req<S['http.ModelDTO']>, 'pricing'> & { pricing: ModelPricing }
export type ApiKey = Omit<Req<S['http.ApiKeyDTO']>, 'expireAt' | 'lastUsedAt'> & {
  expireAt: string | null
  lastUsedAt: string | null
}
export type ApiKeyDetail = ApiKey & { key: string }
export type McpToken = Omit<Req<S['http.McpTokenDTO']>, 'expireAt' | 'lastUsedAt'> & {
  expireAt: string | null
  lastUsedAt: string | null
}
/** 创建响应：token 仅此一次返回 */
export type McpTokenCreated = McpToken & { token: string }
/** 场景类型：chat 推理 / embedding 嵌入；创建后不可修改 */
export type SceneTaskType = 'chat' | 'embedding'
export const SCENE_TASK_LABEL: Record<SceneTaskType, string> = { chat: '推理', embedding: '嵌入' }
export type Scene = Omit<
  Req<S['http.SceneDTO']>,
  'activeVersionId' | 'activeVersionNo' | 'activeModelId' | 'activeFallbackModelId' | 'activatedAt' | 'taskType'
> & { activeVersionId: number | null; activeVersionNo: number | null; activeModelId: number | null; activeFallbackModelId: number | null; activatedAt: string | null; taskType: SceneTaskType }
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
export type CallLogDetail = Req<S['http.CallLogDetailDTO']> // price 为调用当时的单价快照（缓存价已解析）
export type CallLogPage = { total: number; page: number; pageSize: number; items: CallLogItem[] }
// 审计日志（仅超级管理员）
export type AuditLog = Omit<Req<S['http.AuditLogDTO']>, 'detail' | 'operatorId' | 'workspaceId'> & {
  detail: Record<string, unknown>
  operatorId: number | null
  workspaceId: number | null
}
export type AuditLogPage = { total: number; page: number; pageSize: number; items: AuditLog[] }
export type AuditLogQuery = {
  operator?: string
  action?: string
  targetType?: string
  source?: string
  success?: boolean
  from?: string
  to?: string
  keyword?: string
  page?: number
  pageSize?: number
}
export type UsagePoint = Req<S['http.UsagePointDTO']>
export type UsageRank = Req<S['http.UsageRankDTO']>

// 实时监控：无样本/平台不支持的指标后端返回 null，这里显式声明为可空。
type Nullify<T, K extends keyof T> = Omit<T, K> & { [P in K]: T[P] | null }
export type RealtimeWindow = Nullify<
  Req<S['http.RealtimeWindowDTO']>,
  'errorRate' | 'fallbackRate' | 'p50Ms' | 'p95Ms' | 'p99Ms' | 'ttfbP50Ms' | 'ttfbP95Ms'
>
export type RealtimePoint = Req<S['http.RealtimePointDTO']>
export type RealtimeEntity = Nullify<Req<S['http.RealtimeEntityDTO']>, 'errorRate' | 'p95Ms'>
export type RealtimeHost = Nullify<
  Req<S['http.RealtimeHostDTO']>,
  | 'cpuPercent' | 'load1' | 'load5' | 'load15' | 'memUsedBytes' | 'memTotalBytes' | 'memPercent'
  | 'swapUsedBytes' | 'swapTotalBytes' | 'diskPercent' | 'netRxBps' | 'netTxBps'
>
export type RealtimeRuntime = Nullify<Req<S['http.RealtimeRuntimeDTO']>, 'fds'>
export type RealtimeHTTPGroup = Nullify<Req<S['http.RealtimeHTTPGroupDTO']>, 'rate5xx' | 'p50Ms' | 'p95Ms' | 'p99Ms'>
export type RealtimeRoute = Nullify<Req<S['http.RealtimeRouteDTO']>, 'p95Ms'>
export type RealtimeAlert = Req<S['http.RealtimeAlertDTO']>
export type RealtimeSystem = Omit<Req<S['http.RealtimeSystemDTO']>, 'host' | 'runtime' | 'http' | 'db' | 'logQueue' | 'alerts'> & {
  host: RealtimeHost
  db: Req<S['http.RealtimeDBDTO']>
  logQueue: Req<S['http.RealtimeLogQueueDTO']>
  runtime: RealtimeRuntime
  http: { inflight: number; groups: RealtimeHTTPGroup[]; routes: RealtimeRoute[] }
  alerts: RealtimeAlert[]
}
/** 仅超级管理员的响应含 system。 */
export type Realtime = Omit<Req<S['http.RealtimeResponse']>, 'w1' | 'w5' | 'w15' | 'series' | 'providers' | 'models' | 'system'> & {
  w1: RealtimeWindow
  w5: RealtimeWindow
  w15: RealtimeWindow
  series: RealtimePoint[]
  providers: RealtimeEntity[]
  models: RealtimeEntity[]
  system?: RealtimeSystem
}

export type SceneVersionInput = {
  // 嵌入场景不含提示词模板、变量与调用参数，后端会忽略
  promptTemplate?: PromptMessage[]
  variableDefs?: VariableDef[]
  params?: Record<string, unknown>
  modelId: number
  fallbackModelId?: number | null
  timeoutMs: number
  retryTimes: number
  remark?: string
  /** 乐观锁：编辑时所见的最新版本 ID（0 = 尚无版本），不一致时后端返回 409 */
  expectedLatestVersionId?: number
}

// ---------- 调试台 ----------

export type PlaygroundInputMode = 'form' | 'json' | 'text'
export type PlaygroundOptions = { protocol?: 'chat_completions' | 'responses'; stream?: boolean; debug?: boolean; bizId?: string; versionNo?: string; dimensions?: string; onlyKey?: boolean; input?: { form?: Record<string, string>; json?: string; text?: string } }
export type PlaygroundSession = Omit<Req<S['http.PlaygroundSessionDTO']>, 'options' | 'inputMode'> & {
  inputMode: PlaygroundInputMode
  options: PlaygroundOptions
}
export type PlaygroundMessage = Omit<Req<S['http.PlaygroundMessageDTO']>, 'debug' | 'role' | 'status'> & {
  role: 'user' | 'assistant'
  status: 'success' | 'failed' | 'interrupted'
  /** debug=true 时网关回显的上游请求 */
  debug: unknown
}
export type PlaygroundSessionDetail = PlaygroundSession & { messages: PlaygroundMessage[] }
export type PlaygroundSessionPage = { total: number; page: number; pageSize: number; items: PlaygroundSession[] }
export type PlaygroundMessageInput = Partial<Omit<PlaygroundMessage, 'id' | 'role' | 'status' | 'createdAt'>> & {
  role: 'user' | 'assistant'
  status?: 'success' | 'failed' | 'interrupted'
}
export type PlaygroundSessionSync = {
  apiKeyId: number
  sceneCode: string
  inputMode: PlaygroundInputMode
  options: PlaygroundOptions
}

export type CallLogQuery = {
  from?: string
  to?: string
  sceneCode?: string
  versionId?: number
  modelId?: number
  status?: string
  entryType?: string
  /** 调用来源：api / playground（调试台） */
  source?: string
  apiKeyId?: number
  clientIp?: string
  traceId?: string
  bizId?: string
  page?: number
  pageSize?: number
}

// ---------- 评测（二期） ----------

export type EvalDataset = {
  id: number
  sceneId: number
  sceneCode: string
  name: string
  description: string
  itemCount: number
  createdBy: string
  createdAt: string
  updatedAt: string
}
export type EvalItem = {
  id: number
  input: Record<string, unknown>
  expectedOutput: unknown
  tags: string[]
  sourceLogId: number | null
  createdBy: string
  createdAt: string
}
export type EvalItemPage = { total: number; page: number; pageSize: number; items: EvalItem[] }
export type EvalFromLogsInput = {
  dryRun?: boolean
  logIds?: number[]
  from?: string
  to?: string
  versionId?: number
  modelId?: number
  status?: string
  apiKeyId?: number
  traceId?: string
  bizId?: string
  limit?: number
}
export type EvalFromLogsResult = { matched: number; added: number; skipped: number; truncated: boolean }
export type EvalImportError = { row: number; field?: string; reason: string }
export type EvalImportResult = { added: number; skipped: number; errors: EvalImportError[] }

export type EvalRule = { type: string; fields?: string[]; pattern?: string }
export type EvalJudge = { model_id: number; prompt: string; weight: number }
export type EvalConfigOverride = {
  promptTemplate?: PromptMessage[]
  variableDefs?: VariableDef[]
  params?: Record<string, unknown>
  modelId?: number
  fallbackModelId?: number
  clearFallback?: boolean
  timeoutMs?: number
  retryTimes?: number
}
export type EvalCandidateInput = { name?: string; versionId?: number; override?: EvalConfigOverride }
export type EvalTaskInput = {
  name: string
  datasetId: number
  baselineVersionId?: number
  candidates: EvalCandidateInput[]
  concurrency?: number
  passScore?: number
  rules?: EvalRule[]
  ruleWeight?: number
  judge?: EvalJudge
}
export type EvalEstimate = {
  items: number
  configs: number
  baselineMax: number
  baselineMin: number
  candidateCalls: number
  judgeCalls: number
  totalMax: number
  totalMin: number
  concurrency: number
}
export type EvalCandidate = {
  id: number
  kind: 'baseline' | 'candidate'
  name: string
  sceneVersionId: number | null
  publishedVersionId: number | null
}
export type EvalTaskStatus = 'pending' | 'running' | 'completed' | 'failed' | 'cancelled'
export type EvalTask = {
  id: number
  name: string
  datasetId: number
  datasetName?: string
  sceneId: number
  sceneCode?: string
  status: EvalTaskStatus
  totalCount: number
  doneCount: number
  errorMsg: string
  config: { concurrency: number; passScore: number; rules: EvalRule[] | null; ruleWeight: number; judge: EvalJudge | null }
  startedAt: string | null
  finishedAt: string | null
  createdBy: string
  createdAt: string
  candidates?: EvalCandidate[]
  estimate?: EvalEstimate
}
export type EvalTaskPage = { total: number; page: number; pageSize: number; items: EvalTask[] }
export type EvalConfigReport = {
  candidateId: number
  kind: 'baseline' | 'candidate'
  name: string
  total: number
  success: number
  failed: number
  avgScore: number | null
  passRate: number | null
  formatRate: number | null
  failRate: number | null
  avgLatencyMs: number
  p95LatencyMs: number
  promptTokens: number
  completionTokens: number
  judgeTokens: number
  diffAvgScore: number | null
  diffPassRate: number | null
  diffFailRate: number | null
  diffAvgLatencyMs: number | null
  diffTokens: number | null
}
export type EvalReport = {
  taskId: number
  status: EvalTaskStatus
  totalCount: number
  doneCount: number
  passScore: number
  configs: EvalConfigReport[]
}
export type EvalResult = {
  id: number
  candidateId: number
  output: string
  score: number | null
  autoScore: number | null
  manualScore: number | null
  manualBy: string
  manualAt: string | null
  manualNote: string
  detail: { note?: string; judge_reason?: string; rules?: { type: string; passed: boolean; skipped?: boolean; reason?: string }[] }
  formatOk: boolean | null
  reusedLogId: number | null
  promptTokens: number
  completionTokens: number
  latencyMs: number
  status: string
  errorMsg: string
}
export type EvalCompareRow = { item: EvalItem; results: EvalResult[] }
export type EvalComparePage = { total: number; page: number; pageSize: number; items: EvalCompareRow[] }
export type EvalPublishResult = { versionId: number; versionNo: number; created: boolean; activated: boolean }

// 首次安装向导
export type SetupPrefill = Req<S['http.SetupPrefillDTO']>
export type SetupEmail = { endpoint: string; apiKey: string; fromAddress: string; fromName: string }
export type SetupStatus = Omit<Req<S['http.SetupStatusResponse']>, 'databasePrefill' | 'email'> & {
  databasePrefill?: SetupPrefill
  email?: SetupEmail
}
export type SetupCheck = Req<S['http.SetupCheckDTO']>
export type SetupTestResult = Omit<Req<S['http.SetupTestResponse']>, 'checks'> & { checks: SetupCheck[] }
export type SetupDatabaseInput = {
  dbType: 'local' | 'remote'
  host?: string
  port?: number
  user?: string
  password?: string
  database?: string
  sslMode?: string
}
export type ExistingDataAction = 'reset' | 'skip'
export type SetupInitializeInput = SetupDatabaseInput & {
  adminUsername: string
  adminPassword: string
  sessionSecret?: string
  email?: Partial<SetupEmail>
  existingDataAction?: ExistingDataAction
  resetConfirm?: string
}

export type MemberRole = 'admin' | 'member'
export type WorkspaceMember = {
  userId: number
  username: string
  displayName: string
  email: string
  role: MemberRole
  joinedAt: string
  lastLoginAt: string | null
  status: 'active' | 'disabled'
}
export type WorkspaceMembers = { canManage: boolean; members: WorkspaceMember[] }
export type Invitation = {
  id: number
  email: string
  role: MemberRole
  status: 'pending' | 'expired'
  invitedBy: string
  expiresAt: string
  lastSentAt: string | null
  lastSendError: string
  createdAt: string
}
export type InviteResult = {
  invitation: Invitation
  inviteUrl: string
  emailSent: boolean
  sendError: string
}
export type InvitationPreview = {
  workspaceName: string
  email: string
  role: MemberRole
  invitedBy: string
  expiresAt: string
  userExists: boolean
}

// SQL 控制台（后端 swagger 未纳入生成类型前手写）
export type SqlExecResult = {
  columns: string[]
  rows: (string | null)[][]
  truncated: boolean
  commandTag: string
  affected: number
  elapsedMs: number
}
