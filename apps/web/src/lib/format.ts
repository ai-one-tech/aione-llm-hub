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
