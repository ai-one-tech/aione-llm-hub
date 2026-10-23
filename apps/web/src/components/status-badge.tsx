import { Badge } from '@/components/ui/badge'

const MAP: Record<string, { text: string; variant: 'default' | 'secondary' | 'destructive' | 'outline' }> = {
  active: { text: '启用', variant: 'default' },
  disabled: { text: '停用', variant: 'secondary' },
  archived: { text: '已归档', variant: 'outline' },
  success: { text: '成功', variant: 'default' },
  failed: { text: '失败', variant: 'destructive' },
  interrupted: { text: '中断', variant: 'secondary' },
}

export function StatusBadge({ status }: { status: string }) {
  const m = MAP[status] ?? { text: status, variant: 'outline' as const }
  return <Badge variant={m.variant}>{m.text}</Badge>
}
