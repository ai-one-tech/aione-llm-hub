import { format } from 'date-fns'

/** 后端返回 RFC3339 时间，统一按本地时区展示。 */
export function fmtTime(t?: string | null) {
  return t ? format(new Date(t), 'yyyy-MM-dd HH:mm:ss') : '-'
}

export function fmtNum(n?: number | null) {
  return (n ?? 0).toLocaleString('zh-CN')
}
