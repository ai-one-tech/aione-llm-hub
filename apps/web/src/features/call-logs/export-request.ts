// 把调用日志里记录的客户端请求导出为 curl / .http（IDEA、VS Code REST Client 格式）文本。
// 日志中的凭证头已脱敏，导出时统一换成占位符；这些头由工具自行生成，也不导出。

const SKIP_HEADERS = new Set(['host', 'content-length', 'connection', 'accept-encoding', 'transfer-encoding'])
const CREDENTIAL_HEADERS = new Set(['authorization', 'x-api-key'])

export interface ExportableRequest { method: string; url: string; headers: [string, string][]; body: string }

/** 解析 clientRequest（{path, headers, body} 的 JSON 串）；无记录或无路径时返回 null。 */
export function parseClientRequest(raw: string | undefined, origin: string): ExportableRequest | null {
  if (!raw) return null
  let o: { path?: string; headers?: Record<string, string>; body?: unknown }
  try { o = JSON.parse(raw) } catch { return null }
  if (!o.path) return null
  const headers: [string, string][] = []
  for (const [k, v] of Object.entries(o.headers ?? {})) {
    const lk = k.toLowerCase()
    if (SKIP_HEADERS.has(lk)) continue
    if (lk === 'authorization') headers.push([k, 'Bearer <YOUR_API_KEY>'])
    else if (CREDENTIAL_HEADERS.has(lk)) headers.push([k, '<YOUR_API_KEY>'])
    else headers.push([k, v])
  }
  const body = typeof o.body === 'string' ? o.body : o.body == null ? '' : JSON.stringify(o.body, null, 2)
  return { method: body ? 'POST' : 'GET', url: origin + o.path, headers, body }
}

const shq = (s: string) => `'${s.replace(/'/g, `'\\''`)}'`

export function toCurl(r: ExportableRequest): string {
  const lines = [`curl -X ${r.method} ${shq(r.url)}`]
  for (const [k, v] of r.headers) lines.push(`  -H ${shq(`${k}: ${v}`)}`)
  if (r.body) lines.push(`  -d ${shq(r.body)}`)
  return lines.join(' \\\n')
}

export function toHttp(r: ExportableRequest): string {
  const head = [`${r.method} ${r.url}`, ...r.headers.map(([k, v]) => `${k}: ${v}`)].join('\n')
  return r.body ? `${head}\n\n${r.body}\n` : `${head}\n`
}
