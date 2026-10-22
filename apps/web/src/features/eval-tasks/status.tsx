import type { EvalTaskStatus } from '@/api/types'
import { Badge } from '@/components/ui/badge'

const MAP: Record<EvalTaskStatus, { text: string; variant: 'default' | 'secondary' | 'destructive' | 'outline' }> = {
  pending: { text: '待执行', variant: 'outline' },
  running: { text: '运行中', variant: 'default' },
  completed: { text: '已完成', variant: 'secondary' },
  failed: { text: '失败', variant: 'destructive' },
  cancelled: { text: '已取消', variant: 'outline' },
}

export function TaskStatusBadge({ status }: { status: EvalTaskStatus }) {
  const m = MAP[status]
  return <Badge variant={m.variant}>{m.text}</Badge>
}

export function ProgressBar({ done, total }: { done: number; total: number }) {
  const pct = total > 0 ? Math.min(100, Math.round((done / total) * 100)) : 0
  return (
    <div className='flex items-center gap-2'>
      <div className='h-2 w-28 overflow-hidden rounded-full bg-muted'>
        <div className='h-full bg-primary transition-all' style={{ width: `${pct}%` }} />
      </div>
      <span className='text-xs tabular-nums text-muted-foreground'>{done}/{total}</span>
    </div>
  )
}
