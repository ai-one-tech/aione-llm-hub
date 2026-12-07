import { format } from 'date-fns'

/** 后端返回 RFC3339 时间，统一按本地时区展示。 */
export function fmtTime(t?: string | null) {
  return t ? format(new Date(t), 'yyyy-MM-dd HH:mm:ss') : '-'
}

export function fmtNum(n?: number | null) {
  return (n ?? 0).toLocaleString('zh-CN')
}

/** token 数自动换算单位：≥1B 用 B，≥1M 用 M，≥1K 用 K，否则原样。 */
export function fmtTokens(n?: number | null) {
  const v = n ?? 0
  const abs = Math.abs(v)
  const trim = (x: number) => String(Number(x.toFixed(2)))
  if (abs >= 1e9) return `${trim(v / 1e9)}B`
  if (abs >= 1e6) return `${trim(v / 1e6)}M`
  if (abs >= 1e3) return `${trim(v / 1e3)}K`
  return fmtNum(v)
}

/** 费用（元）：≥1 保留 2 位；<1 保留 4 位；极小值保留 6 位；0 显示 0。 */
export function fmtCost(n?: number | null) {
  const v = n ?? 0
  if (v === 0) return '0'
  const abs = Math.abs(v)
  if (abs >= 1) return v.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
  return String(Number(v.toFixed(abs >= 0.0001 ? 4 : 6)))
}

/** 单价输入：空串 → null（缓存价），否则按数字。 */
export function parsePrice(s: string): number | null {
  const t = s.trim()
  return t === '' ? null : Number(t)
}
