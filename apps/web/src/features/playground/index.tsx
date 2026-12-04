import { useEffect, useMemo, useRef, useState } from 'react'
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { ChevronRight, Eye, History, MoreHorizontal, Pencil, Plus, Send, Square, Trash2, Upload } from 'lucide-react'
import { toast } from 'sonner'
import { apiKeyApi, callLogApi, modelApi, playgroundApi, providerApi, sceneApi } from '@/api/client'
import type { PlaygroundInputMode, PlaygroundOptions, PlaygroundMessage, PlaygroundMessageInput, PlaygroundSession } from '@/api/types'
import { useWorkspaceId } from '@/hooks/use-workspace'
import { fmtTime } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Field } from '@/components/form-field'
import { PageShell } from '@/components/page-shell'
import { SearchSelect } from '@/components/search-select'
import { StatusBadge } from '@/components/status-badge'
import { WorkspaceGate } from '@/components/workspace-gate'
import { SceneConfigSheet } from '@/features/call-logs/scene-config'
import { SceneTypeBadge } from '@/features/scenes/scene-type-badge'
import { VersionDialog, type VersionDialogState } from '@/features/scenes/version-dialog'
import { MessageCard, Panel, PrettyPre } from '@/features/call-logs/shared'
import { type ImportedInput, parseRequestText, toImportedInput } from './import-request'
import { loadPrefs, putDraft, savePrefs, type SceneDraft } from './prefs'
import { AttachmentChips, AttachmentPicker } from './attachments'
import { type Attachment, type AttachmentRef, type CallOptions, type InputValues, PROTOCOLS, type Protocol, buildUserContent, checkSourceUrl, errorText, listScenes, makeClient, previewStore, previewsFromDebug, runCall, runEmbedding, toRef } from './chat'

const MODE_LABEL: Record<PlaygroundInputMode, string> = { form: '变量表单', json: '原始 JSON', text: '纯文本' }

/** 从会话最后一条 user 消息还原输入：表单/JSON 为变量对象，纯文本为原文 */
function restoreInput(mode: PlaygroundInputMode, messages: PlaygroundMessage[]): Pick<InputValues, 'mode' | 'form' | 'json' | 'text'> {
  const out = { mode, form: {} as Record<string, string>, json: '{}', text: '' }
  const last = [...messages].reverse().find((m) => m.role === 'user')
  if (!last) return out
  if (mode === 'text') return { ...out, text: last.content }
  try {
    const obj = JSON.parse(last.content) as Record<string, unknown>
    out.json = JSON.stringify(obj, null, 2)
    for (const [k, v] of Object.entries(obj)) out.form[k] = typeof v === 'string' ? v : JSON.stringify(v)
  } catch {
    // 内容不是 JSON：保持空值
  }
  return out
}

/** 会话 options 里保存的输入快照（三种模式的内容都在），缺失的字段不覆盖 */
function savedInput(v: PlaygroundOptions['input']): Partial<Pick<InputValues, 'form' | 'json' | 'text'>> {
  if (!v) return {}
  const out: Partial<Pick<InputValues, 'form' | 'json' | 'text'>> = {}
  if (v.form && typeof v.form === 'object') out.form = v.form
  if (typeof v.json === 'string') out.json = v.json
  if (typeof v.text === 'string') out.text = v.text
  return out
}

let localId = 0 // 保存失败时本地展示用的临时消息 ID（负数，避免与库内 ID 冲突）

/** 切换工作空间时整体重建，使上次的选择按各自工作空间恢复 */
export function Playground({ scene, fromLog }: { scene?: string; fromLog?: number }) {
  const ws = useWorkspaceId()
  return <PlaygroundInner key={ws ?? 0} initialScene={scene} fromLog={fromLog} />
}

/** 变量表单/JSON 取各字段的值，纯文本取原文；压缩空白并截断。 */
function valuesPreview(content: string, mode: PlaygroundInputMode): string {
  let text = content
  if (mode !== 'text') {
    try {
      text = Object.values(JSON.parse(content) as Record<string, unknown>).map((v) => (typeof v === 'string' ? v : JSON.stringify(v))).join(' / ')
    } catch {
      // 保持原文
    }
  }
  return text.replace(/\s+/g, ' ').trim().slice(0, 30)
}

function PlaygroundInner({ initialScene, fromLog }: { initialScene?: string; fromLog?: number }) {
  const ws = useWorkspaceId()
  const [prefs] = useState(() => loadPrefs(ws))
  const qc = useQueryClient()
  const sessionsKey = ['playground-sessions', ws]

  const [activeId, setActiveId] = useState<number | null>(null)
  const [messages, setMessages] = useState<PlaygroundMessage[]>([])
  const [rawKeyId, setKeyId] = useState(prefs.keyId)
  const [rawScene, setScene] = useState(initialScene ?? prefs.scene)
  // 空串 = 生效版本（model 只传 sceneCode）；否则为所选版本号，以 sceneCode@v<N> 调用
  const [versionNo, setVersionNo] = useState(() => prefs.drafts[initialScene ?? prefs.scene]?.versionNo ?? '')
  const draftsRef = useRef(prefs.drafts)
  // 从场景列表跳转进来时要能选到所有场景，故强制不按 Key 过滤
  const [onlyKey, setOnlyKey] = useState(initialScene ? false : prefs.onlyKeyScenes)
  const [input, setInput] = useState<InputValues>(() => {
    const d = prefs.drafts[initialScene ?? prefs.scene]
    return { mode: prefs.mode, form: d?.form ?? {}, json: d?.json ?? '{}', text: d?.text ?? '' }
  })
  const [opt, setOpt] = useState<CallOptions>({ protocol: prefs.protocol, stream: prefs.stream, debug: prefs.debug, bizId: prefs.bizId })
  const [viewingVersion, setViewingVersion] = useState(false)
  const [versionDialog, setVersionDialog] = useState<VersionDialogState | null>(null)
  const [dimensions, setDimensions] = useState('') // 嵌入场景的 dimensions，空串 = 不传
  const [live, setLive] = useState<{ user: string; content: string; media: AttachmentRef[]; previews: string[] } | null>(null)
  // 多模态附件只保留在内存：文件内容不随会话保存，会话里只记摘要（含 x_source_url）
  const [attachments, setAttachments] = useState<Attachment[]>([])
  const [keyLost, setKeyLost] = useState(false)
  const [renaming, setRenaming] = useState<PlaygroundSession | null>(null)
  const [removing, setRemoving] = useState<PlaygroundSession | null>(null)
  const abortRef = useRef<AbortController | null>(null)
  // 进入页面时只自动定位一次到最近会话；之后（含手动新建会话）不再自动切换
  const autoOpenedRef = useRef(fromLog != null)
  // 自动定位完成前不渲染「新会话」占位行，避免闪一下
  const [booting, setBooting] = useState(fromLog == null)

  const keys = useQuery({ queryKey: ['api-keys', ws], queryFn: apiKeyApi.list, enabled: ws != null })
  // 会话列表按页滚动加载；offset 分页下新会话插入会让相邻页重叠，按 id 去重
  const sessions = useInfiniteQuery({
    queryKey: sessionsKey,
    queryFn: ({ pageParam }) => playgroundApi.list(pageParam),
    initialPageParam: 1,
    getNextPageParam: (last) => (last.page * last.pageSize < last.total ? last.page + 1 : undefined),
    enabled: ws != null,
  })
  const sessionItems = useMemo(() => {
    const seen = new Set<number>()
    return (sessions.data?.pages ?? []).flatMap((p) => p.items).filter((x) => !seen.has(x.id) && !!seen.add(x.id))
  }, [sessions.data])
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = sessions
  const moreRef = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const el = moreRef.current
    if (!el || !hasNextPage) return
    const io = new IntersectionObserver((es) => { if (es[0].isIntersecting && !isFetchingNextPage) void fetchNextPage() })
    io.observe(el)
    return () => io.disconnect()
  }, [hasNextPage, isFetchingNextPage, fetchNextPage, sessionItems.length])

  // 记住的 Key/场景可能已被删除或不再可调用：加载完成后若不存在则视为未选择
  const keyId = keys.data && !keys.data.some((k) => String(k.id) === rawKeyId) ? '' : rawKeyId

  // 明文 Key 只留在内存：不写本地存储，组件卸载/切换后立即丢弃缓存
  const keyDetail = useQuery({
    queryKey: ['playground-key', keyId],
    queryFn: () => apiKeyApi.detail(Number(keyId)),
    enabled: !!keyId,
    staleTime: Infinity,
    gcTime: 0,
  })
  const client = useMemo(() => (keyDetail.data ? makeClient(keyDetail.data.key) : null), [keyDetail.data])

  // 默认列出工作空间内全部场景；勾选「只显示虚拟密钥关联的场景」时改用对外模型列表接口（受 Key 白名单约束）
  // 明文 Key 不放进 queryKey（会暴露在缓存/开发工具中），以 keyId 区分即可
  // eslint-disable-next-line @tanstack/query/exhaustive-deps
  const keyScenes = useQuery({
    queryKey: ['playground-scenes', keyId],
    queryFn: () => listScenes(client!),
    enabled: onlyKey && !!client,
    retry: false,
    gcTime: 0,
  })
  const allScenes = useQuery({ queryKey: ['scenes', ws], queryFn: sceneApi.list, enabled: ws != null })

  const sceneOptions = onlyKey
    ? (keyScenes.data ?? []).map((c) => ({ value: c.id, label: c.description || c.id, tag: <SceneTypeBadge type={c.taskType} />, hint: c.description ? c.id : undefined }))
    : (allScenes.data ?? []).map((c) => ({
        value: c.sceneCode,
        label: `${c.name}${c.activeVersionId ? '' : '（未生效）'}`,
        tag: <SceneTypeBadge type={c.taskType} />,
        hint: c.sceneCode,
        keywords: c.description,
      }))
  const sceneTypeOf = new Map((allScenes.data ?? []).map((c) => [c.sceneCode, c.taskType]))
  const sceneLoaded = onlyKey ? keyScenes.data : allScenes.data
  const scene = sceneLoaded && !sceneOptions.some((x) => x.value === rawScene) ? '' : rawScene
  const keyInfo = keyScenes.data?.find((x) => x.id === scene)
  const picked = allScenes.data?.find((x) => x.sceneCode === scene)

  // 版本列表：已归档的不可调用；默认（空串）走生效版本，也可指定任一版本以 sceneCode@vN 测试
  const versions = useQuery({
    queryKey: ['playground-scene-versions', ws, picked?.id],
    queryFn: () => sceneApi.versions(picked!.id),
    enabled: !!picked,
  })
  const usable = (versions.data ?? []).filter((v) => v.status !== 'archived')
  const chosenNo = usable.some((v) => String(v.versionNo) === versionNo) ? versionNo : ''
  // 当前实际使用的版本：指定版本，或生效版本
  const curVersion = chosenNo ? usable.find((v) => String(v.versionNo) === chosenNo) : usable.find((v) => v.id === picked?.activeVersionId)
  const vars = curVersion?.variableDefs ?? (onlyKey && !chosenNo ? (keyInfo?.variables ?? []) : [])
  const isEmbedding = onlyKey ? keyInfo?.taskType === 'embedding' : picked?.taskType === 'embedding'
  // 版本的查看 / 修改复用场景版本管理里的组件；模型名需带供应商，与版本管理一致
  const models = useQuery({ queryKey: ['models', ws], queryFn: () => modelApi.list(), enabled: ws != null })
  const providers = useQuery({ queryKey: ['providers', ws], queryFn: providerApi.list, enabled: ws != null })
  const modelLabel = (id: number) => {
    const m = models.data?.find((x) => x.id === id)
    if (!m) return `#${id}`
    const p = providers.data?.find((x) => x.id === m.providerId)
    return p ? `${p.name} / ${m.name}` : m.name
  }
  const sceneReady = onlyKey ? !!keyInfo : !!picked
  const sceneName = onlyKey ? keyInfo?.description || scene : picked?.name || scene
  const model = chosenNo ? `${scene}@v${chosenNo}` : scene
  const versionOptions = usable.map((v) => ({
    value: String(v.versionNo),
    label: `v${v.versionNo}${v.id === picked?.activeVersionId ? '（生效中）' : ''}`,
    hint: `${scene}@v${v.versionNo}`,
    keywords: v.remark,
  }))
  const sceneLoading = onlyKey ? keyScenes.isLoading : allScenes.isLoading

  // 记住最后一次的选择（keys/scenes 未加载完时 keyId/scene 保持原值，不会误清）
  useEffect(() => {
    // 变量值与所选版本按场景记住，刷新页面或切换场景后回来仍在
    if (scene) draftsRef.current = putDraft(draftsRef.current, scene, { versionNo, form: input.form, json: input.json, text: input.text })
    savePrefs(ws, { keyId, scene: onlyKey && !keyId ? '' : scene, mode: input.mode, protocol: opt.protocol, stream: opt.stream, debug: opt.debug, onlyKeyScenes: onlyKey, bizId: opt.bizId, drafts: draftsRef.current })
  }, [ws, keyId, scene, onlyKey, input, versionNo, opt.protocol, opt.stream, opt.debug, opt.bizId])


  const changeKey = (v: string) => {
    setKeyId(v)
    if (onlyKey) setScene('')
    setKeyLost(false)
  }
  const applyDraft = (d?: SceneDraft) => {
    setVersionNo(d?.versionNo ?? '')
    setInput((s) => ({ ...s, form: d?.form ?? {}, json: d?.json ?? '{}', text: d?.text ?? '' }))
  }
  const changeScene = (v: string) => { setScene(v); applyDraft(draftsRef.current[v]) }

  const newSession = () => { autoOpenedRef.current = true; setBooting(false); setActiveId(null); setMessages([]); setLive(null); setAttachments([]) }

  // 导入 curl / http：按请求体新建会话并填充（虚拟密钥保持当前选择，凭证不从文本取）
  const [importOpen, setImportOpen] = useState(false)
  const applyImport = (i: ImportedInput) => {
    const m = /^(.*)@v(\d+)$/.exec(i.model)
    let obj: Record<string, unknown> | null = null
    try {
      const v: unknown = JSON.parse(i.content)
      if (v && typeof v === 'object' && !Array.isArray(v)) obj = v as Record<string, unknown>
    } catch {
      // 不是 JSON：按纯文本
    }
    newSession()
    setOnlyKey(false)
    setScene(m ? m[1] : i.model)
    setVersionNo(m ? m[2] : '')
    setInput(obj
      ? { mode: 'form', form: Object.fromEntries(Object.entries(obj).map(([k, v]) => [k, typeof v === 'string' ? v : JSON.stringify(v)])), json: JSON.stringify(obj, null, 2), text: '' }
      : { mode: 'text', form: {}, json: '{}', text: i.content })
    setOpt((o) => ({ ...o, protocol: i.protocol, stream: i.stream, debug: i.debug, bizId: i.bizId }))
    setImportOpen(false)
    toast.success('已导入，请确认虚拟密钥后发送')
  }

  const openSession = async (s: PlaygroundSession) => {
    try {
      const d = await playgroundApi.get(s.id)
      setActiveId(d.id)
      setMessages(d.messages)
      setScene(d.sceneCode)
      setVersionNo(typeof d.options.versionNo === 'string' ? d.options.versionNo : '')
      // 旧会话没有记录该勾选，保持当前状态
      if (typeof d.options.onlyKey === 'boolean') setOnlyKey(d.options.onlyKey)
      setDimensions(typeof d.options.dimensions === 'string' ? d.options.dimensions : '')
      setInput((x) => ({ ...x, ...restoreInput(d.inputMode, d.messages), ...savedInput(d.options.input) }))
      setOpt({ protocol: d.options.protocol === 'responses' ? 'responses' : 'chat_completions', stream: !!d.options.stream, debug: !!d.options.debug, bizId: d.options.bizId ?? [...d.messages].reverse().find((m) => m.role === 'user')?.bizId ?? '' })
      // 会话只记 apiKeyId：Key 已删除则无法继续发送，需重新选择
      const alive = keys.data?.some((k) => k.id === d.apiKeyId)
      setKeyId(alive ? String(d.apiKeyId) : '')
      setKeyLost(!alive)
    } catch {
      toast.error('会话不存在或已被删除')
      qc.invalidateQueries({ queryKey: sessionsKey })
    }
  }

  // 默认定位到最近一个会话（列表按更新时间倒序）；需等 Key 列表就绪，才能判断会话的 Key 是否还在
  useEffect(() => {
    if (autoOpenedRef.current) return
    if (sessions.isError) { autoOpenedRef.current = true; setBooting(false); return }
    if (!sessions.data || !keys.data) return
    autoOpenedRef.current = true
    const latest = sessionItems[0]
    if (!latest) { setBooting(false); return }
    void openSession(latest).finally(() => setBooting(false))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sessions.data, sessions.isError, keys.data])

  // 从调用日志「去测试」进入：等 Key 列表就绪后，按日志的请求填充为一个新会话（只应用一次）
  const logSrc = useQuery({ queryKey: ['call-log', fromLog], queryFn: () => callLogApi.get(fromLog!), enabled: fromLog != null })
  const logAppliedRef = useRef(false)
  useEffect(() => {
    const log = logSrc.data
    if (fromLog == null || logAppliedRef.current) return
    if (logSrc.isError) { logAppliedRef.current = true; toast.error('调用日志不存在，无法带入'); return }
    if (!log || !keys.data) return
    logAppliedRef.current = true
    /* eslint-disable react-hooks/set-state-in-effect -- 一次性把日志请求带入表单 */
    const vars = log.inputVars ?? {}
    const hasVars = Object.keys(vars).length > 0
    const lastUser = [...(log.renderedMessages ?? [])].reverse().find((m) => m.role === 'user')?.content ?? ''
    const alive = keys.data.some((k) => k.id === log.apiKeyId)
    setActiveId(null); setMessages([]); setLive(null); setAttachments([]); setBooting(false)
    setOnlyKey(false)
    setScene(log.sceneCode)
    setVersionNo(String(log.versionNo))
    setKeyId(alive ? String(log.apiKeyId) : '')
    setKeyLost(!alive)
    setInput(hasVars
      ? { mode: 'form', form: Object.fromEntries(Object.entries(vars).map(([k, v]) => [k, typeof v === 'string' ? v : JSON.stringify(v)])), json: JSON.stringify(vars, null, 2), text: '' }
      : { mode: 'text', form: {}, json: '{}', text: typeof lastUser === 'string' ? lastUser : '' })
    setOpt((o) => ({ ...o, protocol: log.apiPath?.includes('/responses') ? 'responses' : 'chat_completions', stream: log.stream, bizId: log.bizId ?? '' }))
    /* eslint-enable react-hooks/set-state-in-effect */
  }, [fromLog, logSrc.data, logSrc.isError, keys.data])

  const rename = useMutation({
    mutationFn: (v: { id: number; title: string }) => playgroundApi.rename(v.id, v.title),
    onSuccess: () => { toast.success('已重命名'); setRenaming(null); qc.invalidateQueries({ queryKey: sessionsKey }) },
  })
  const remove = useMutation({
    mutationFn: (id: number) => playgroundApi.remove(id),
    onSuccess: (_, id) => {
      toast.success('已删除')
      setRemoving(null)
      if (id === activeId) newSession()
      qc.invalidateQueries({ queryKey: sessionsKey })
    },
  })

  // 每次发送固定追加「用户输入 + 调用结果」两条消息，按此成对分组为一次调用
  const rounds = useMemo(() => groupRounds(messages), [messages])

  const canSend = !!client && !!scene && !(onlyKey && keyScenes.isError) && !live

  const send = async () => {
    if (!client || !scene) return
    let content: string
    if (isEmbedding) {
      if (!input.text.trim()) { toast.error('请输入 input'); return }
      if (dimensions.trim() && !/^[1-9]\d*$/.test(dimensions.trim())) { toast.error('dimensions 必须是正整数'); return }
      content = input.text
    } else {
      const built = buildUserContent(input, vars)
      if (built.error !== undefined) { toast.error(built.error); return }
      content = built.content
    }
    const media = isEmbedding ? [] : attachments
    const badSource = media.map(checkSourceUrl).find(Boolean)
    if (badSource) { toast.error(badSource); return }
    const refs = media.map(toRef)
    const ctl = new AbortController()
    abortRef.current = ctl
    setLive({ user: content, content: '', media: refs, previews: media.map((a) => a.dataUrl) })
    const r = isEmbedding
      ? await runEmbedding(client, model, content, dimensions, opt, ctl.signal)
      : await runCall(client, model, content, { ...opt, media }, ctl.signal, (acc) => setLive({ user: content, content: acc, media: refs, previews: media.map((a) => a.dataUrl) }))
    abortRef.current = null
    setLive(null)

    const sync = { apiKeyId: Number(keyId), sceneCode: scene, inputMode: isEmbedding ? 'text' as const : input.mode, options: { protocol: opt.protocol, stream: opt.stream, debug: opt.debug, versionNo: chosenNo, onlyKey, bizId: opt.bizId, ...(isEmbedding ? { dimensions: dimensions.trim() } : {}), input: { form: input.form, json: input.json, text: input.text } } }
    const batch: PlaygroundMessageInput[] = [
      // 附件摘要放在 user 消息的 debug 字段（不含文件内容）
      { role: 'user', content, bizId: opt.bizId.trim(), debug: refs.length ? { attachments: refs } : null },
      {
        role: 'assistant', content: r.content, status: r.status, errorMsg: r.errorMsg, traceId: r.traceId, bizId: opt.bizId.trim(),
        latencyMs: r.latencyMs, firstTokenMs: r.firstTokenMs, promptTokens: r.promptTokens, completionTokens: r.completionTokens, debug: r.debug ?? null, rawResponse: r.rawResponse,
      } as PlaygroundMessageInput,
    ]
    try {
      let sid = activeId
      if (sid == null) {
        // 标题 = 虚拟密钥描述 + 场景描述 + 表单值（会话列表里一眼分辨是谁、测什么、传了什么）
        const keyName = keys.data?.find((k) => String(k.id) === keyId)?.name ?? ''
                const title = [keyName, sceneName, valuesPreview(content, input.mode)].filter(Boolean).join(' · ')
        sid = (await playgroundApi.create({ ...sync, title })).id
        setActiveId(sid)
      }
      const saved = await playgroundApi.append(sid, { ...sync, messages: batch })
      const uid = saved.messages.find((x) => x.role === 'user')?.id
      if (uid != null && media.length) previewStore.set(uid, media.map((a) => a.dataUrl))
      setMessages((m) => [...m, ...saved.messages])
      qc.invalidateQueries({ queryKey: sessionsKey })
    } catch {
      // 保存失败不影响本次结果展示
      toast.error('调用已完成，但保存到会话失败')
      const now = new Date().toISOString()
      const localUser = localId - 1 // 下面 batch 第一条 user 消息将使用的临时 ID
      if (media.length) previewStore.set(localUser, media.map((x) => x.dataUrl))
      setMessages((m) => [...m, ...batch.map((b) => ({
        id: --localId, role: b.role, content: b.content ?? '', status: b.status ?? 'success', errorMsg: b.errorMsg ?? '', traceId: b.traceId ?? '',
        bizId: b.bizId ?? '', latencyMs: b.latencyMs ?? 0, firstTokenMs: b.firstTokenMs ?? 0, promptTokens: b.promptTokens ?? 0,
        completionTokens: b.completionTokens ?? 0, debug: b.debug, rawResponse: b.rawResponse ?? '', createdAt: now,
      }))])
    }
  }

  const keyOptions = (keys.data ?? []).map((k) => {
    const expired = !!k.expireAt && new Date(k.expireAt) < new Date()
    const flag = k.status !== 'active' ? '（已停用）' : expired ? '（已过期）' : ''
    return { value: String(k.id), label: `${k.name}${flag}`, hint: k.keyMasked }
  })

  return (
    <PageShell
      title='调试台'
      fixed
      description='选择虚拟密钥后，以标准 OpenAI SDK 调用本系统的对外接口，测试场景效果与连通性；会话仅自己可见。'
    >
      <WorkspaceGate>
        <div className='grid min-h-0 flex-1 gap-4 overflow-y-auto lg:grid-cols-[360px_1fr] lg:grid-rows-[minmax(0,1fr)] lg:overflow-visible'>
          <aside className='flex min-h-0 flex-col gap-2'>
            <div className='flex shrink-0 gap-2'>
              <Button className='min-w-0 flex-1' variant='outline' onClick={newSession}><Plus />新建会话</Button>
              <Button variant='outline' onClick={() => setImportOpen(true)}><Upload />导入</Button>
            </div>
            <div className='min-h-0 flex-1 space-y-2 overflow-auto'>
              {/* 尚未发送的新会话：发送第一条消息时才会在服务器创建，先以占位行显示当前所处位置 */}
              {activeId == null && !booting && (
                <div className='space-y-2 rounded-md border border-primary bg-muted px-3 py-3 text-sm'>
                  <div className='truncate'>新会话</div>
                  <div className='truncate text-xs text-muted-foreground'>尚未发送，发送后保存到列表</div>
                </div>
              )}
              {sessions.data && sessionItems.length === 0 && activeId != null && <p className='py-6 text-center text-sm text-muted-foreground'>暂无会话</p>}
              {sessionItems.map((s) => (
                <div
                  key={s.id}
                  className={cn('group flex items-center gap-1 rounded-md border px-3 py-3 text-sm hover:bg-muted', s.id === activeId && 'border-primary bg-muted')}
                >
                  <button type='button' className='min-w-0 flex-1 space-y-2 text-start' onClick={() => openSession(s)}>
                    <div className='truncate'>{s.title}</div>
                    <div className='flex items-center justify-between gap-2 text-xs text-muted-foreground'>
                      <span className='flex min-w-0 items-center gap-1.5'>
                        {sceneTypeOf.get(s.sceneCode) && <SceneTypeBadge type={sceneTypeOf.get(s.sceneCode)!} className='shrink-0 px-1.5 py-0 text-[10px]' />}
                        <span className='truncate font-mono'>{s.sceneCode || '-'}</span>
                      </span>
                      <span className='shrink-0' title='最后发送时间'>{fmtTime(s.updatedAt)}</span>
                    </div>
                  </button>
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button variant='ghost' size='icon' className='size-7 shrink-0' aria-label='会话操作'><MoreHorizontal /></Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align='end'>
                      <DropdownMenuItem onClick={() => setRenaming(s)}><Pencil />重命名</DropdownMenuItem>
                      <DropdownMenuItem className='text-destructive' onClick={() => setRemoving(s)}><Trash2 />删除</DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </div>
              ))}
              {hasNextPage && <div ref={moreRef} className='py-2 text-center text-xs text-muted-foreground'>{isFetchingNextPage ? '加载中…' : '\u00a0'}</div>}
            </div>
          </aside>

          <section className='flex min-h-0 min-w-0 flex-col gap-4 overflow-y-auto'>
            <div className='shrink-0 space-y-4 rounded-md border p-4'>
            <div className='grid gap-3 sm:grid-cols-[1fr_2fr]'>
              <Field label='虚拟密钥' required>
                <SearchSelect value={keyId} onChange={changeKey} allLabel='请选择虚拟密钥' placeholder='搜索 Key 备注' options={keyOptions} />
              </Field>
              <Field label='场景' required>
                <div className='flex items-center gap-3'>
                  <div className='min-w-0 flex-1'>
                    <SearchSelect
                      value={scene}
                      onChange={changeScene}
                      allLabel={onlyKey && !keyId ? '请先选择虚拟密钥' : sceneLoading ? '加载中…' : '请选择场景'}
                      placeholder='搜索 sceneCode 或描述'
                      options={sceneOptions}
                    />
                  </div>
                  <label className='flex shrink-0 items-center gap-1.5 text-sm'>
                    <Checkbox checked={onlyKey} onCheckedChange={(v) => { setOnlyKey(v === true); setScene('') }} />
                    只显示虚拟密钥关联的场景
                  </label>
                </div>
              </Field>
            </div>

            {scene && (
              <div className='space-y-3'>
                <Field label='场景版本' hint='不指定时调用生效版本；指定后以 sceneCode@v<版本号> 作为 model 发送'>
                  <div className='grid items-center gap-3 sm:grid-cols-[1fr_2fr]'>
                    <div className='min-w-0'>
                      <SearchSelect
                        value={chosenNo}
                        onChange={setVersionNo}
                        allLabel={`生效版本${curVersion && !chosenNo ? `（v${curVersion.versionNo}）` : picked && !picked.activeVersionId ? '（暂无）' : ''}`}
                        placeholder='搜索版本号或备注'
                        options={versionOptions}
                      />
                    </div>
                    <div className='flex min-w-0 items-center gap-2'>
                      <span className='min-w-0 truncate font-mono text-xs text-muted-foreground'>model: {model}</span>
                      {picked && (
                        <div className='ms-auto flex shrink-0 gap-1'>
                          {curVersion && (
                            <>
                              <Button variant='ghost' size='sm' onClick={() => setViewingVersion(true)}><Eye />查看</Button>
                              <Button variant='ghost' size='sm' onClick={() => setVersionDialog({ mode: 'edit', base: curVersion })}><Pencil />修改</Button>
                            </>
                          )}
                          <Button variant='ghost' size='sm' asChild>
                            <Link to='/scenes/$sceneId' params={{ sceneId: String(picked.id) }} target='_blank'><History />版本管理</Link>
                          </Button>
                        </div>
                      )}
                    </div>
                  </div>
                </Field>
                {curVersion && curVersion.promptTemplate.length > 0 && (
                  <Collapsible className='rounded-md border'>
                    <CollapsibleTrigger className='group flex w-full items-center gap-1 px-3 py-2 text-sm font-medium'>
                      <ChevronRight className='size-4 transition-transform group-data-[state=open]:rotate-90' />
                      提示词模板 · v{curVersion.versionNo}
                      <span className='font-normal text-muted-foreground'>（{curVersion.promptTemplate.length} 条消息）</span>
                    </CollapsibleTrigger>
                    <CollapsibleContent className='max-h-80 space-y-2 overflow-y-auto border-t p-3'>
                      {curVersion.promptTemplate.map((m, i) => <MessageCard key={i} role={m.role ?? ''} content={m.content ?? ''} />)}
                    </CollapsibleContent>
                  </Collapsible>
                )}
              </div>
            )}

            {keyLost && !keyId && (
              <Alert variant='destructive'><AlertDescription>该会话使用的虚拟密钥已被删除，历史内容仍可查看；继续发送请重新选择虚拟密钥。</AlertDescription></Alert>
            )}
            {keyDetail.isError && <Alert variant='destructive'><AlertDescription>读取虚拟密钥失败：{errorText(keyDetail.error)}</AlertDescription></Alert>}
            {onlyKey && keyScenes.isError && <Alert variant='destructive'><AlertDescription>该 Key 不可用：{errorText(keyScenes.error)}</AlertDescription></Alert>}
            {onlyKey && keyScenes.data?.length === 0 && <Alert><AlertDescription>该 Key 当前没有可调用的场景（场景需有生效版本，且在 Key 白名单内）。</AlertDescription></Alert>}

            <div className='space-y-3'>
              {isEmbedding ? (
                <div className='grid gap-3 sm:grid-cols-[2fr_1fr]'>
                  <Field label='input' required hint='待向量化的文本，原样发给上游'>
                    <Textarea className='min-h-28 max-h-[calc(5lh+1rem+2px)] overflow-y-auto' value={input.text} onChange={(e) => setInput((s) => ({ ...s, text: e.target.value }))} />
                  </Field>
                  <Field label='维度（dimensions）' hint='可选；留空由模型决定，需模型支持自定义维度'>
                    <Input type='number' min={1} step={1} value={dimensions} placeholder='如 1024' onChange={(e) => setDimensions(e.target.value)} />
                  </Field>
                </div>
              ) : (
                <>
              <Tabs value={input.mode} onValueChange={(v) => setInput((s) => ({ ...s, mode: v as PlaygroundInputMode }))}>
                <TabsList>
                  {(Object.keys(MODE_LABEL) as PlaygroundInputMode[]).map((m) => <TabsTrigger key={m} value={m}>{MODE_LABEL[m]}</TabsTrigger>)}
                </TabsList>
              </Tabs>

              {input.mode === 'form' && (
                <div className='space-y-3'>
                  {!scene && <p className='text-sm text-muted-foreground'>请先选择场景</p>}
                  {sceneReady && !versions.isLoading && vars.length === 0 && <p className='text-sm text-muted-foreground'>该场景无变量，直接发送即可（按场景模板渲染）。</p>}
                  <div className='grid gap-3 sm:grid-cols-2'>
                    {vars.map((v) => (
                      <Field key={v.name} label={v.name} required={v.required && !v.default} desc={v.description || undefined}>
                        <Input
                          value={input.form[v.name] ?? ''}
                          placeholder={v.default ? `默认：${v.default}` : ''}
                          onChange={(e) => setInput((s) => ({ ...s, form: { ...s.form, [v.name]: e.target.value } }))}
                        />
                      </Field>
                    ))}
                  </div>
                </div>
              )}
              {input.mode === 'json' && (
                <Field label='变量（JSON 对象）' hint='缺失的变量使用场景默认值'>
                  <Textarea className='min-h-28 max-h-[calc(20lh+1rem+2px)] overflow-y-auto font-mono text-xs' value={input.json} onChange={(e) => setInput((s) => ({ ...s, json: e.target.value }))} />
                </Field>
              )}
              {input.mode === 'text' && (
                <Field label='文本' hint='不渲染场景模板，消息原样发给上游'>
                  <Textarea className='min-h-28 max-h-[calc(20lh+1rem+2px)] overflow-y-auto' value={input.text} onChange={(e) => setInput((s) => ({ ...s, text: e.target.value }))} />
                </Field>
              )}
              <AttachmentPicker value={attachments} onChange={setAttachments} disabled={!!live} />

                </>
              )}

              <div className='flex flex-wrap items-center gap-4'>
                {!isEmbedding && (
                  <>
                <Tabs value={opt.protocol} onValueChange={(v) => setOpt((o) => ({ ...o, protocol: v as Protocol }))}>
                  <TabsList>
                    {PROTOCOLS.map((p) => <TabsTrigger key={p.value} value={p.value} title={p.path}>{p.label}</TabsTrigger>)}
                  </TabsList>
                </Tabs>
                <label className='flex items-center gap-2 text-sm'><Switch checked={opt.stream} onCheckedChange={(v) => setOpt((o) => ({ ...o, stream: v }))} />流式</label>
                <label className='flex items-center gap-2 text-sm'><Switch checked={opt.debug} onCheckedChange={(v) => setOpt((o) => ({ ...o, debug: v }))} />debug</label>
                  </>
                )}
                <div className='w-56'><Input placeholder='biz_id（可选）' value={opt.bizId} onChange={(e) => setOpt((o) => ({ ...o, bizId: e.target.value }))} /></div>
                <div className='ms-auto flex gap-2'>
                  {live
                    ? <Button variant='outline' onClick={() => abortRef.current?.abort()}><Square />停止</Button>
                    : <Button disabled={!canSend} onClick={send}><Send />发送</Button>}
                </div>
              </div>
            </div>

            </div>

            <div className='min-h-48 flex-1 space-y-3 overflow-y-auto rounded-md border p-4'>
              {rounds.length === 0 && !live && <p className='py-12 text-center text-sm text-muted-foreground'>发送一次调用，结果会显示在这里</p>}
              {live && (
                <RoundShell no={rounds.length + 1} time='进行中'>
                  <MessageCard role='user' content={live.user} />
                  <AttachmentChips items={live.media} previews={live.previews} />
                  <div className='space-y-2 rounded-md bg-muted p-3'>
                    <Badge variant='outline'>assistant · 生成中…</Badge>
                    <PrettyPre className='text-sm break-words whitespace-pre-wrap' text={live.content || '…'} />
                  </div>
                </RoundShell>
              )}
              {/* 最新的调用在最上面；序号仍按先后顺序编号 */}
              {rounds.map((r, i) => ({ r, no: i + 1 })).reverse().map(({ r, no }) => <RoundItem key={r.user?.id ?? r.assistant?.id} no={no} round={r} />)}
            </div>
          </section>
        </div>

        {picked && curVersion && (
          <>
            <SceneConfigSheet open={viewingVersion} onClose={() => setViewingVersion(false)} sceneId={picked.id} versionId={curVersion.id} sceneCode={picked.sceneCode} modelName={modelLabel} onEdit={(v) => { setViewingVersion(false); setVersionDialog({ mode: 'edit', base: v }) }} />
            <VersionDialog
              sceneId={picked.id}
              taskType={picked.taskType}
              latestVersionId={versions.data?.[0]?.id ?? 0}
              state={versionDialog}
              onClose={() => setVersionDialog(null)}
              onSaved={() => {
                qc.invalidateQueries({ queryKey: ['playground-scene-versions', ws, picked.id] })
                qc.invalidateQueries({ queryKey: ['scenes', ws] })
              }}
            />
          </>
        )}
        <ImportDialog open={importOpen} onClose={() => setImportOpen(false)} onApply={applyImport} />
        <RenameDialog key={renaming?.id ?? 0} target={renaming} onClose={() => setRenaming(null)} onSubmit={(title) => renaming && rename.mutate({ id: renaming.id, title })} pending={rename.isPending} />
        <ConfirmDialog
          open={!!removing}
          onOpenChange={(o) => !o && setRemoving(null)}
          title='删除会话'
          desc={`确定删除「${removing?.title ?? ''}」？会话及其全部消息将不再可见。`}
          confirmText='删除'
          cancelBtnText='取消'
          destructive
          isLoading={remove.isPending}
          handleConfirm={() => removing && remove.mutate(removing.id)}
        />
      </WorkspaceGate>
    </PageShell>
  )
}

type Round = { user?: PlaygroundMessage; assistant?: PlaygroundMessage }

function groupRounds(ms: PlaygroundMessage[]): Round[] {
  const out: Round[] = []
  for (const m of ms) {
    const last = out[out.length - 1]
    if (m.role === 'user') out.push({ user: m })
    else if (last && !last.assistant) last.assistant = m
    else out.push({ assistant: m })
  }
  return out
}

/** 一次调用：序号 + 时间，输入与结果放在同一个框内 */
function RoundShell({ no, time, children }: { no: number; time: string; children: React.ReactNode }) {
  return (
    <div className='overflow-hidden rounded-md border'>
      <div className='flex items-center justify-between border-b bg-muted/40 px-3 py-1.5 text-xs text-muted-foreground'>
        <span className='font-medium text-foreground'>第 {no} 次调用</span>
        <span>{time}</span>
      </div>
      <div className='space-y-2 p-3'>{children}</div>
    </div>
  )
}

function RoundItem({ no, round }: { no: number; round: Round }) {
  const first = round.user ?? round.assistant
  const emb = isEmbeddingResult(round.assistant)
  return (
    <RoundShell no={no} time={fmtTime(first?.createdAt)}>
      {round.user && <MessageItem m={round.user} embedding={emb} debug={round.assistant?.debug} />}
      {round.assistant && <MessageItem m={round.assistant} embedding={emb} />}
    </RoundShell>
  )
}

// embedding 的结果没有单独字段标识，以原始响应里的 object 类型判断（旧会话同样适用）
function isEmbeddingResult(m?: PlaygroundMessage) {
  return !!m?.rawResponse && /"object":\s*"embedding"/.test(m.rawResponse)
}

function MessageItem({ m, embedding, debug }: { m: PlaygroundMessage; embedding: boolean; debug?: unknown }) {
  if (m.role === 'user') {
    const files = (m.debug as { attachments?: AttachmentRef[] } | null)?.attachments ?? []
    return (
      <>
        <MessageCard role={embedding ? '输入' : 'user'} content={m.content} />
        <AttachmentChips items={files} previews={previewStore.get(m.id) ?? previewsFromDebug(debug, files)} />
      </>
    )
  }
  const dbg = m.debug == null ? '' : JSON.stringify(m.debug, null, 2)
  return (
    <div className='space-y-2 rounded-md bg-muted p-3'>
      <div className='flex flex-wrap items-center gap-2 text-xs text-muted-foreground'>
        <Badge variant='outline'>{embedding ? '向量结果' : 'assistant'}</Badge>
        <StatusBadge status={m.status} />
        <span>{m.latencyMs} ms</span>
        {m.firstTokenMs > 0 && <span>首 token {m.firstTokenMs} ms</span>}
        <span>{embedding ? `输入 token ${m.promptTokens}` : `token ${m.promptTokens} / ${m.completionTokens}`}</span>
        {m.bizId && <span>biz_id: {m.bizId}</span>}
        {m.traceId && (
          <Link to='/call-logs' search={{ traceId: m.traceId }} className='font-mono text-primary underline-offset-2 hover:underline' title='日志可能已超过保留期被清理'>
            {m.traceId}
          </Link>
        )}
      </div>
      {m.errorMsg && <p className='text-sm text-destructive'>{m.errorMsg}</p>}
      {m.content && <PrettyPre className='text-sm break-words whitespace-pre-wrap' text={m.content} />}
      {m.rawResponse && (
        <details className='group'>
          <summary className='cursor-pointer text-xs text-muted-foreground select-none'>原始响应（上游返回）</summary>
          <div className='mt-1'><Panel label='' text={m.rawResponse} /></div>
        </details>
      )}
      {dbg && <Panel label='debug：发给上游的请求' text={dbg} />}
    </div>
  )
}

function RenameDialog({ target, onClose, onSubmit, pending }: { target: PlaygroundSession | null; onClose: () => void; onSubmit: (t: string) => void; pending: boolean }) {
  const [title, setTitle] = useState(target?.title ?? '')
  return (
    <Dialog open={!!target} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader><DialogTitle>重命名会话</DialogTitle></DialogHeader>
        <Input value={title} maxLength={100} onChange={(e) => setTitle(e.target.value)} />
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button disabled={!title.trim() || pending} onClick={() => onSubmit(title.trim())}>保存</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** 粘贴 curl 或 .http 文本，解析出场景、协议与输入后回填调试台。 */
function ImportDialog({ open, onClose, onApply }: { open: boolean; onClose: () => void; onApply: (i: ImportedInput) => void }) {
  const [text, setText] = useState('')
  const submit = () => {
    const req = parseRequestText(text)
    if (!req) { toast.error('无法识别：请粘贴 curl 命令或 .http 格式的请求'); return }
    const input = toImportedInput(req)
    if (!input) { toast.error('请求体不是合法 JSON，或缺少 model 字段'); return }
    onApply(input)
    setText('')
  }
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-2xl'>
        <DialogHeader><DialogTitle>导入请求</DialogTitle></DialogHeader>
        <p className='text-sm text-muted-foreground'>粘贴从调用详情导出的 curl 或 HTTP 文本。将按 model 选中场景与版本，最后一条 user 消息若是 JSON 对象则作为变量填入表单，否则作为纯文本；Authorization 不会被导入。</p>
        <Textarea className='h-64 font-mono text-xs' value={text} onChange={(e) => setText(e.target.value)} placeholder={'curl -X POST \'http://host/v1/chat/completions\' \\\n  -H \'Content-Type: application/json\' \\\n  -d \'{...}\'\n\n或\n\nPOST http://host/v1/chat/completions\nContent-Type: application/json\n\n{...}'} />
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button disabled={!text.trim()} onClick={submit}>导入</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
