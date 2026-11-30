import OpenAI from 'openai'
import type { PlaygroundInputMode, VariableDef } from '@/api/types'

// ---------- 客户端 ----------

/**
 * 测试页完全走对外的 OpenAI 协议：用所选 Key 调用同源的 /v1。
 * dangerouslyAllowBrowser：这是管理员在自己浏览器里用自己的 Key 做测试，明文 Key 只存在于内存。
 * X-Call-Source 让网关把这些调用标记为测试调用，评测集不会拉取。
 */
export function makeClient(apiKey: string) {
  return new OpenAI({
    apiKey,
    baseURL: `${window.location.origin}/v1`,
    dangerouslyAllowBrowser: true,
    defaultHeaders: { 'X-Call-Source': 'playground' },
    maxRetries: 0,
  })
}

/** /v1/models 与 /v1/models/{sceneCode} 在标准字段外附带的场景信息 */
export type ModelInfo = {
  id: string
  description: string
  taskType: 'chat' | 'embedding'
  variables: { name: string; required: boolean; default?: string; description: string }[]
}

const toInfo = (m: Partial<ModelInfo> & { id: string; task_type?: string }): ModelInfo => ({
  id: m.id,
  description: m.description ?? '',
  taskType: m.task_type === 'embedding' ? 'embedding' : 'chat',
  variables: m.variables ?? [],
})

/** 模型列表已附带描述与变量定义，无需再逐个检索 */
export async function listScenes(client: OpenAI): Promise<ModelInfo[]> {
  const page = await client.models.list()
  return page.data.map((m) => toInfo(m as unknown as Parameters<typeof toInfo>[0]))
}

// ---------- 输入 ----------

export type InputValues = {
  mode: PlaygroundInputMode
  form: Record<string, string>
  json: string
  text: string
}

/** 返回 user 消息内容；非法时返回错误文案（按字段名聚合）。 */
export function buildUserContent(
  v: InputValues,
  vars: Pick<VariableDef, 'name' | 'required' | 'default'>[],
): { content: string; error?: undefined } | { error: string; content?: undefined } {
  if (v.mode === 'text') {
    if (!v.text.trim()) return { error: '请输入内容' }
    return { content: v.text }
  }
  if (v.mode === 'json') {
    let parsed: unknown
    try {
      parsed = JSON.parse(v.json)
    } catch {
      return { error: '不是合法的 JSON' }
    }
    if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) return { error: '必须是 JSON 对象，如 {"name":"张三"}' }
    return { content: JSON.stringify(parsed) }
  }
  // 变量表单：空值且有默认值的变量不发送，由网关补齐
  const missing = vars.filter((x) => x.required && !x.default && !(v.form[x.name] ?? '').trim()).map((x) => x.name)
  if (missing.length > 0) return { error: `缺少必填变量：${missing.join('、')}` }
  const obj: Record<string, string> = {}
  for (const x of vars) {
    const val = v.form[x.name] ?? ''
    if (val !== '') obj[x.name] = val
  }
  return { content: JSON.stringify(obj) }
}

// ---------- 多模态附件 ----------

/** 待发送的附件：文件内容以 data URL 留在内存中，不落库；sourceUrl 对应网关扩展字段 x_source_url。 */
export type Attachment = { id: string; name: string; mime: string; size: number; dataUrl: string; sourceUrl: string }
/** 随会话保存的附件摘要（不含内容），sourceUrl 即 x_source_url */
export type AttachmentRef = { name: string; mime: string; size: number; source: string }

/** 刚发送的附件预览（消息 ID → data URL，与附件摘要按序对应）；只在当前页面内存里，刷新后只剩来源地址可看。 */
export const previewStore = new Map<number, string[]>()

/**
 * 从 debug 回显（发给上游的请求）里取图片 base64，按附件摘要的顺序一一对应：
 * 刷新后内存预览已丢失时，仍可用上游实际收到的 base64 显示图片。未开 debug 时取不到，返回空数组。
 */
export function previewsFromDebug(debug: unknown, refs: AttachmentRef[]): string[] {
  const imgs: string[] = []
  const walk = (v: unknown) => {
    if (typeof v === 'string') { if (v.startsWith('data:image/')) imgs.push(v) }
    else if (Array.isArray(v)) v.forEach(walk)
    else if (v && typeof v === 'object') Object.values(v).forEach(walk)
  }
  walk(debug)
  let n = 0
  return refs.map((r) => (r.mime.startsWith('image/') ? imgs[n++] ?? '' : ''))
}

export const MAX_FILE_BYTES = 20 * 1024 * 1024
export const MAX_TOTAL_BYTES = 32 * 1024 * 1024 // base64 后约 43 MiB，低于网关默认请求体上限 64 MiB

const EXT_MIME: Record<string, string> = { pdf: 'application/pdf', mp3: 'audio/mpeg', wav: 'audio/wav', mp4: 'video/mp4', mov: 'video/quicktime', webm: 'video/webm', txt: 'text/plain', md: 'text/markdown', csv: 'text/csv', json: 'application/json' }

/** 读取文件为附件；浏览器识别不出类型时按扩展名补 mime。 */
export function readAttachment(file: File): Promise<Attachment> {
  const ext = file.name.split('.').pop()?.toLowerCase() ?? ''
  const mime = file.type || EXT_MIME[ext] || 'application/octet-stream'
  return new Promise((resolve, reject) => {
    const fr = new FileReader()
    fr.onerror = () => reject(new Error(`读取失败：${file.name}`))
    fr.onload = () => {
      // readAsDataURL 的 mime 以浏览器识别为准，统一替换成上面补全后的 mime
      const b64 = String(fr.result).split(',', 2)[1] ?? ''
      resolve({ id: `${Date.now()}-${Math.random().toString(36).slice(2)}`, name: file.name, mime, size: file.size, dataUrl: `data:${mime};base64,${b64}`, sourceUrl: '' })
    }
    fr.readAsDataURL(file)
  })
}

/** x_source_url 必须是 http(s) 地址；返回错误文案或空串。 */
export function checkSourceUrl(a: Attachment): string {
  const u = a.sourceUrl.trim()
  if (u && !/^https?:\/\/\S+$/i.test(u)) return `${a.name} 的原始地址必须是 http(s) 链接`
  return ''
}

export const toRef = (a: Attachment): AttachmentRef => ({ name: a.name, mime: a.mime, size: a.size, source: a.sourceUrl.trim() })

const audioFormat = (mime: string) => {
  const sub = mime.split('/')[1] ?? ''
  return sub === 'mpeg' ? 'mp3' : sub.startsWith('x-') || sub === 'wave' ? 'wav' : sub
}

/**
 * 按协议把附件转为内容片段：图片 / 音频 / 视频 / 其他文件各用对应的片段类型，
 * 有原始地址时写入顶层 x_source_url（网关转发上游前剥离，日志只保留该地址）。
 */
export function mediaPart(a: Attachment, protocol: Protocol): Record<string, unknown> {
  const src = a.sourceUrl.trim() ? { x_source_url: a.sourceUrl.trim() } : {}
  const kind = a.mime.split('/')[0]
  if (kind === 'image') {
    return protocol === 'responses' ? { type: 'input_image', image_url: a.dataUrl, ...src } : { type: 'image_url', image_url: { url: a.dataUrl }, ...src }
  }
  if (kind === 'audio') return { type: 'input_audio', input_audio: { data: a.dataUrl.split(',', 2)[1] ?? '', format: audioFormat(a.mime) }, ...src }
  if (kind === 'video') return { type: 'video_url', video_url: { url: a.dataUrl }, ...src }
  return protocol === 'responses'
    ? { type: 'input_file', filename: a.name, file_data: a.dataUrl, ...src }
    : { type: 'file', file: { filename: a.name, file_data: a.dataUrl }, ...src }
}

// ---------- 调用 ----------

/** 对外协议的官方名称：Chat Completions（/v1/chat/completions）与 Responses（/v1/responses） */
export type Protocol = 'chat_completions' | 'responses'
export const PROTOCOLS: { value: Protocol; label: string; path: string }[] = [
  { value: 'chat_completions', label: 'Chat Completions', path: '/v1/chat/completions' },
  { value: 'responses', label: 'Responses', path: '/v1/responses' },
]

export type CallOptions = { protocol: Protocol; stream: boolean; debug: boolean; bizId: string; /** 随最后一条 user 消息发送的附件 */ media?: Attachment[] }

export type CallResult = {
  status: 'success' | 'failed' | 'interrupted'
  content: string
  errorMsg: string
  traceId: string
  latencyMs: number
  firstTokenMs: number
  promptTokens: number
  completionTokens: number
  debug: unknown
  /** 上游原始响应（与 debug 开关无关）：非流式为响应体（不含 debug 字段），流式为逐事件一行 */
  rawResponse: string
}

type Usage = { prompt_tokens?: number; completion_tokens?: number }
type Chunk = { choices?: { delta?: { content?: string | null } }[]; usage?: Usage | null; debug?: unknown }

const abortLike = (e: unknown) => e instanceof Error && (e.name === 'AbortError' || e instanceof OpenAI.APIUserAbortError)

/** 从 SDK 错误中取网关返回的 trace_id（错误体或响应头）。 */
function traceOfError(e: unknown): string {
  if (!(e instanceof OpenAI.APIError)) return ''
  const body = e.error as { trace_id?: string } | undefined
  const h = e.headers as unknown as { get?: (k: string) => string | null } | undefined
  return body?.trace_id ?? h?.get?.('x-trace-id') ?? ''
}

/** 按所选协议发起一次调用。 */
export function runCall(
  client: OpenAI,
  scene: string,
  content: string,
  opt: CallOptions,
  signal: AbortSignal,
  onDelta: (acc: string) => void,
): Promise<CallResult> {
  return opt.protocol === 'responses' ? runResponses(client, scene, content, opt, signal, onDelta) : runChat(client, scene, content, opt, signal, onDelta)
}

/**
 * 发起一次 Chat Completions 调用。流式时通过 onDelta 逐步回调累计内容；
 * debug 回显（流式为首个 data 事件）不会混入回复内容。
 */
export async function runChat(
  client: OpenAI,
  scene: string,
  content: string,
  opt: CallOptions,
  signal: AbortSignal,
  onDelta: (acc: string) => void,
): Promise<CallResult> {
  const start = performance.now()
  const r: CallResult = { status: 'success', content: '', errorMsg: '', traceId: '', latencyMs: 0, firstTokenMs: 0, promptTokens: 0, completionTokens: 0, debug: undefined, rawResponse: '' }
  // debug / biz_id 是网关扩展字段，不在 SDK 类型内，SDK 会原样序列化到请求体
  const body = {
    model: scene,
    messages: [{ role: 'user', content: opt.media?.length ? [{ type: 'text', text: content }, ...opt.media.map((a) => mediaPart(a, 'chat_completions'))] : content }],
    stream: opt.stream,
    ...(opt.stream ? { stream_options: { include_usage: true } } : {}),
    ...(opt.debug ? { debug: true } : {}),
    ...(opt.bizId.trim() ? { biz_id: opt.bizId.trim() } : {}),
  } as unknown as OpenAI.Chat.ChatCompletionCreateParams

  try {
    if (opt.stream) {
      const { data, response } = await client.chat.completions.create({ ...body, stream: true }, { signal }).withResponse()
      r.traceId = response.headers.get('x-trace-id') ?? ''
      const events: string[] = []
      for await (const raw of data) {
        const ch = raw as unknown as Chunk
        if (ch.debug !== undefined) {
          r.debug = ch.debug
          continue // debug 事件不属于上游响应，也不含回复内容
        }
        events.push(JSON.stringify(raw))
        if (ch.usage) {
          r.promptTokens = ch.usage.prompt_tokens ?? r.promptTokens
          r.completionTokens = ch.usage.completion_tokens ?? r.completionTokens
        }
        const delta = ch.choices?.[0]?.delta?.content
        if (delta) {
          if (r.firstTokenMs === 0) r.firstTokenMs = Math.round(performance.now() - start)
          r.content += delta
          onDelta(r.content)
        }
      }
      r.rawResponse = events.join('\n')
    } else {
      const { data, response } = await client.chat.completions.create({ ...body, stream: false }, { signal }).withResponse()
      r.traceId = response.headers.get('x-trace-id') ?? ''
      const d = data as unknown as { choices?: { message?: { content?: string | null } }[]; usage?: Usage; debug?: unknown }
      r.content = d.choices?.[0]?.message?.content ?? ''
      r.promptTokens = d.usage?.prompt_tokens ?? 0
      r.completionTokens = d.usage?.completion_tokens ?? 0
      r.debug = d.debug
      const { debug: _debug, ...upstream } = data as unknown as Record<string, unknown>
      r.rawResponse = JSON.stringify(upstream, null, 2)
    }
  } catch (e) {
    r.traceId = r.traceId || traceOfError(e)
    if (abortLike(e) || signal.aborted) {
      r.status = 'interrupted'
      r.errorMsg = '已手动停止'
    } else {
      // 流式已收到内容后出错视为中断，其余为失败
      r.status = opt.stream && r.content ? 'interrupted' : 'failed'
      r.errorMsg = e instanceof OpenAI.APIError ? `${e.status ?? ''} ${e.message}`.trim() : e instanceof Error ? e.message : String(e)
    }
  }
  r.latencyMs = Math.round(performance.now() - start)
  return r
}

type ResponsesUsage = { input_tokens?: number; output_tokens?: number }
type ResponsesEvent = {
  type?: string
  delta?: string
  message?: string
  debug?: unknown
  response?: { usage?: ResponsesUsage | null; trace_id?: string; error?: { message?: string } | null; incomplete_details?: { reason?: string } | null }
}

/**
 * 发起一次 Responses 调用。流式时通过 onDelta 逐步回调累计内容；
 * debug 回显（流式为独立的 debug 事件）不会混入回复内容。
 */
export async function runResponses(
  client: OpenAI,
  scene: string,
  content: string,
  opt: CallOptions,
  signal: AbortSignal,
  onDelta: (acc: string) => void,
): Promise<CallResult> {
  const start = performance.now()
  const r: CallResult = { status: 'success', content: '', errorMsg: '', traceId: '', latencyMs: 0, firstTokenMs: 0, promptTokens: 0, completionTokens: 0, debug: undefined, rawResponse: '' }
  // debug / biz_id 是网关扩展字段，不在 SDK 类型内，SDK 会原样序列化到请求体
  const body = {
    model: scene,
    input: opt.media?.length ? [{ role: 'user', content: [{ type: 'input_text', text: content }, ...opt.media.map((a) => mediaPart(a, 'responses'))] }] : content,
    ...(opt.debug ? { debug: true } : {}),
    ...(opt.bizId.trim() ? { biz_id: opt.bizId.trim() } : {}),
  }

  try {
    if (opt.stream) {
      const params = { ...body, stream: true } as unknown as OpenAI.Responses.ResponseCreateParamsStreaming
      const { data, response } = await client.responses.create(params, { signal }).withResponse()
      r.traceId = response.headers.get('x-trace-id') ?? ''
      const events: string[] = []
      for await (const raw of data) {
        const ev = raw as unknown as ResponsesEvent
        if (ev.debug !== undefined) {
          r.debug = ev.debug
          continue // debug 事件不属于上游响应，也不含回复内容
        }
        events.push(JSON.stringify(raw))
        if (ev.type === 'response.output_text.delta' && ev.delta) {
          if (r.firstTokenMs === 0) r.firstTokenMs = Math.round(performance.now() - start)
          r.content += ev.delta
          onDelta(r.content)
        } else if (ev.type === 'response.completed' || ev.type === 'response.incomplete') {
          r.promptTokens = ev.response?.usage?.input_tokens ?? r.promptTokens
          r.completionTokens = ev.response?.usage?.output_tokens ?? r.completionTokens
          r.traceId = r.traceId || ev.response?.trace_id || ''
        } else if (ev.type === 'response.failed') {
          throw new Error(ev.response?.error?.message || '上游返回失败')
        } else if (ev.type === 'error') {
          throw new Error(ev.message || '上游返回错误')
        }
      }
      r.rawResponse = events.join('\n')
    } else {
      const params = { ...body, stream: false } as unknown as OpenAI.Responses.ResponseCreateParamsNonStreaming
      const { data, response } = await client.responses.create(params, { signal }).withResponse()
      r.traceId = response.headers.get('x-trace-id') ?? ''
      const d = data as unknown as ResponsesEvent['response'] & { output?: { content?: { type?: string; text?: string }[] }[]; debug?: unknown }
      r.content = (d?.output ?? []).flatMap((o) => o.content ?? []).filter((c) => c.type === 'output_text').map((c) => c.text ?? '').join('')
      r.promptTokens = d?.usage?.input_tokens ?? 0
      r.completionTokens = d?.usage?.output_tokens ?? 0
      r.traceId = r.traceId || d?.trace_id || ''
      r.debug = d?.debug
      const { debug: _debug, ...upstream } = data as unknown as Record<string, unknown>
      r.rawResponse = JSON.stringify(upstream, null, 2)
    }
  } catch (e) {
    r.traceId = r.traceId || traceOfError(e)
    if (abortLike(e) || signal.aborted) {
      r.status = 'interrupted'
      r.errorMsg = '已手动停止'
    } else {
      r.status = opt.stream && r.content ? 'interrupted' : 'failed'
      r.errorMsg = e instanceof OpenAI.APIError ? `${e.status ?? ''} ${e.message}`.trim() : e instanceof Error ? e.message : String(e)
    }
  }
  r.latencyMs = Math.round(performance.now() - start)
  return r
}

/** 向量只保留前几个分量，避免把整段向量（上千个浮点数）存进会话 */
const VECTOR_PREVIEW = 8

/**
 * 发起一次 embeddings 调用（/v1/embeddings，非流式）。
 * dimensions 为空串时不传（由上游模型决定）；content 为向量数/维度/前几个分量的摘要，rawResponse 为截断向量后的响应体。
 */
export async function runEmbedding(
  client: OpenAI,
  scene: string,
  input: string,
  dimensions: string,
  opt: Pick<CallOptions, 'bizId'>,
  signal: AbortSignal,
): Promise<CallResult> {
  const start = performance.now()
  const r: CallResult = { status: 'success', content: '', errorMsg: '', traceId: '', latencyMs: 0, firstTokenMs: 0, promptTokens: 0, completionTokens: 0, debug: undefined, rawResponse: '' }
  // biz_id 是网关扩展字段；encoding_format 固定 float，否则 SDK 默认按 base64 请求并解码
  const body = {
    model: scene,
    input,
    encoding_format: 'float',
    ...(dimensions.trim() ? { dimensions: Number(dimensions) } : {}),
    ...(opt.bizId.trim() ? { biz_id: opt.bizId.trim() } : {}),
  } as unknown as OpenAI.EmbeddingCreateParams
  try {
    const { data, response } = await client.embeddings.create(body, { signal }).withResponse()
    r.traceId = response.headers.get('x-trace-id') ?? ''
    r.promptTokens = data.usage?.prompt_tokens ?? 0
    const vecs = data.data.map((d) => d.embedding as number[])
    const dim = vecs[0]?.length ?? 0
    const head = vecs[0]?.slice(0, VECTOR_PREVIEW).join(', ') ?? ''
    r.content = `向量数 ${vecs.length} · 维度 ${dim}\n前 ${Math.min(VECTOR_PREVIEW, dim)} 个分量：[${head}${dim > VECTOR_PREVIEW ? ', …' : ''}]`
    const cut = { ...data, data: data.data.map((d) => ({ ...d, embedding: [...(d.embedding as number[]).slice(0, VECTOR_PREVIEW), `…共 ${(d.embedding as number[]).length} 维`] })) }
    r.rawResponse = JSON.stringify(cut, null, 2)
  } catch (e) {
    r.traceId = r.traceId || traceOfError(e)
    if (abortLike(e) || signal.aborted) {
      r.status = 'interrupted'
      r.errorMsg = '已手动停止'
    } else {
      r.status = 'failed'
      r.errorMsg = e instanceof OpenAI.APIError ? `${e.status ?? ''} ${e.message}`.trim() : e instanceof Error ? e.message : String(e)
    }
  }
  r.latencyMs = Math.round(performance.now() - start)
  return r
}

/** 取 OpenAI SDK 错误的可读文案（用于模型列表等非聊天请求）。 */
export function errorText(e: unknown): string {
  if (e instanceof OpenAI.APIError) return `${e.status ?? ''} ${e.message}`.trim()
  return e instanceof Error ? e.message : String(e)
}
