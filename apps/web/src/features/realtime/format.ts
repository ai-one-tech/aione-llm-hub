const DASH = '—'

/** 最多保留 2 位小数，整数不补零。 */
const trim2 = (v: number) => String(Number(v.toFixed(2)))

/** 0..1 的比率 → 百分比；null 表示无样本。 */
export function fmtRate(r: number | null | undefined) {
  return r == null ? DASH : `${(r * 100).toFixed(1)}%`
}

/** 已是百分数（0..100）的值。 */
export function fmtPercent(p: number | null | undefined) {
  return p == null ? DASH : `${p.toFixed(1)}%`
}

export function fmtMs(ms: number | null | undefined) {
  if (ms == null) return DASH
  return ms < 1000 ? `${trim2(ms)} ms` : `${(ms / 1000).toFixed(2)} s`
}

export function fmtBytes(b: number | null | undefined) {
  if (b == null) return DASH
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let v = b
  let i = 0
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${trim2(v)} ${units[i]}`
}

export function fmtBps(b: number | null | undefined) {
  return b == null ? DASH : `${fmtBytes(b)}/s`
}

export function fmtDecimal(n: number | null | undefined, digits = 2) {
  return n == null ? DASH : n.toFixed(digits)
}

export function fmtUptime(sec: number) {
  const d = Math.floor(sec / 86400)
  const h = Math.floor((sec % 86400) / 3600)
  const m = Math.floor((sec % 3600) / 60)
  if (d > 0) return `${d} 天 ${h} 小时`
  if (h > 0) return `${h} 小时 ${m} 分`
  if (m > 0) return `${m} 分钟`
  return `${sec} 秒`
}
