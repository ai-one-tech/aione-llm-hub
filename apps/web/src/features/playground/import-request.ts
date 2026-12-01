// 解析 curl / .http（IDEA、VS Code REST Client）文本为请求；并从网关请求体里还原调试台的各项输入。

export interface ParsedRequest { method: string; url: string; headers: Record<string, string>; body: string }

/** shell 风格分词：支持单/双引号、反斜杠续行与转义。 */
function shellSplit(s: string): string[] {
  const out: string[] = []
  let cur = ''
  let has = false
  let q = ''
  for (let i = 0; i < s.length; i++) {
    const c = s[i]
    if (q === "'") { if (c === "'") q = ''; else cur += c; continue }
    if (q === '"') {
      if (c === '"') q = ''
      else if (c === '\\' && i + 1 < s.length && '"\\$`\n'.includes(s[i + 1])) { if (s[i + 1] !== '\n') cur += s[i + 1]; i++ }
      else cur += c
      continue
    }
    if (c === "'" || c === '"') { q = c; has = true; continue }
    if (c === '\\' && i + 1 < s.length) { if (s[i + 1] !== '\n') cur += s[i + 1]; i++; has = true; continue }
    if (/\s/.test(c)) { if (has || cur) out.push(cur); cur = ''; has = false; continue }
    cur += c
  }
  if (has || cur) out.push(cur)
  return out
}

function parseCurl(text: string): ParsedRequest {
  const t = shellSplit(text.trim())
  let method = ''
  let url = ''
  const headers: Record<string, string> = {}
  const data: string[] = []
  for (let i = 1; i < t.length; i++) {
    const a = t[i]
    const next = () => t[++i] ?? ''
    if (a === '-X' || a === '--request') method = next().toUpperCase()
    else if (a === '-H' || a === '--header') {
      const h = next()
      const k = h.indexOf(':')
      if (k > 0) headers[h.slice(0, k).trim()] = h.slice(k + 1).trim()
    } else if (/^(-d|--data|--data-raw|--data-binary|--data-ascii)$/.test(a)) data.push(next())
    else if (a === '--url') url = next()
    else if (!a.startsWith('-') && !url) url = a
  }
  const body = data.join('&')
  return { method: method || (body ? 'POST' : 'GET'), url, headers, body }
}

function parseHttp(text: string): ParsedRequest {
  const lines = text.replace(/\r\n/g, '\n').split('\n')
  let i = 0
  // 跳过空行、### 分隔与注释
  while (i < lines.length && (!lines[i].trim() || /^\s*(#|\/\/)/.test(lines[i]))) i++
  const first = (lines[i++] ?? '').trim().split(/\s+/)
  const hasMethod = /^[A-Z]+$/.test(first[0] ?? '') && first.length > 1
  const method = hasMethod ? first[0] : 'GET'
  const url = hasMethod ? first[1] : first[0] ?? ''
  const headers: Record<string, string> = {}
  for (; i < lines.length && lines[i].trim(); i++) {
    const k = lines[i].indexOf(':')
    if (k > 0) headers[lines[i].slice(0, k).trim()] = lines[i].slice(k + 1).trim()
  }
  let body = lines.slice(i + 1).join('\n')
  const end = body.search(/^###/m) // 同文件里的下一个请求
  if (end >= 0) body = body.slice(0, end)
  return { method, url, headers, body: body.trim() }
}

/** 自动识别 curl 或 http 格式；无法识别返回 null。 */
export function parseRequestText(text: string): ParsedRequest | null {
  const t = text.trim()
  if (!t) return null
  const r = /^curl\s/i.test(t) ? parseCurl(t) : parseHttp(t)
  return r.url ? r : null
}

export interface ImportedInput {
  model: string
  protocol: 'chat_completions' | 'responses'
  stream: boolean
  debug: boolean
  bizId: string
  /** 最后一条 user 消息的文本（媒体片段忽略） */
  content: string
}

const textOf = (c: unknown): string => {
  if (typeof c === 'string') return c
  if (!Array.isArray(c)) return ''
  return c.map((p) => (p && typeof p === 'object' && typeof (p as { text?: unknown }).text === 'string' ? (p as { text: string }).text : '')).filter(Boolean).join('\n')
}

/** 从网关请求体取调试台输入；缺少 model 返回 null。 */
export function toImportedInput(r: ParsedRequest): ImportedInput | null {
  let b: Record<string, unknown>
  try { b = JSON.parse(r.body) as Record<string, unknown> } catch { return null }
  if (!b || typeof b !== 'object' || typeof b.model !== 'string' || !b.model) return null
  const responses = /\/responses\b/.test(r.url) || (!('messages' in b) && 'input' in b)
  let content = ''
  if (responses) {
    const inp = b.input
    if (typeof inp === 'string') content = inp
    else if (Array.isArray(inp)) {
      const last = [...inp].reverse().find((m) => (m as { role?: string })?.role === 'user')
      content = textOf((last as { content?: unknown } | undefined)?.content)
    }
  } else if (Array.isArray(b.messages)) {
    const last = [...b.messages].reverse().find((m) => (m as { role?: string })?.role === 'user')
    content = textOf((last as { content?: unknown } | undefined)?.content)
  }
  return { model: b.model, protocol: responses ? 'responses' : 'chat_completions', stream: b.stream === true, debug: b.debug === true, bizId: typeof b.biz_id === 'string' ? b.biz_id : '', content }
}
