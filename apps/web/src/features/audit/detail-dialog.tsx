import { useQuery } from '@tanstack/react-query'
import { auditApi } from '@/api/client'
import { fmtTime } from '@/lib/format'
import { errorMessage } from '@/lib/handle-server-error'
import { Badge } from '@/components/ui/badge'
import { Dialog, DialogBody, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { CopyButton } from '@/features/call-logs/shared'
import { SOURCE_LABELS, actionLabel } from './actions'

function Item({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className='grid grid-cols-[88px_1fr] gap-2 text-sm'>
      <span className='text-muted-foreground'>{label}</span>
      <span className='min-w-0 break-words'>{children || <span className='text-muted-foreground'>-</span>}</span>
    </div>
  )
}

export function AuditDetailDialog({ id, onClose }: { id: number | null; onClose: () => void }) {
  const q = useQuery({
    queryKey: ['audit-log', id],
    queryFn: () => auditApi.get(id!),
    enabled: id != null,
  })
  const l = q.data
  const json = l ? JSON.stringify(l.detail, null, 2) : ''
  return (
    <Dialog open={id != null} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-2xl'>
        <DialogHeader>
          <DialogTitle>审计详情</DialogTitle>
        </DialogHeader>
        <DialogBody className='space-y-3'>
          {q.isLoading && <div className='text-sm text-muted-foreground'>加载中…</div>}
          {q.isError && <div className='text-sm text-destructive'>{errorMessage(q.error)}</div>}
          {l && (
            <>
              <div className='space-y-1.5'>
                <Item label='时间'>{fmtTime(l.createdAt)}</Item>
                <Item label='操作人'>{l.operator}</Item>
                <Item label='动作'>
                  {actionLabel(l.action)} <span className='font-mono text-xs text-muted-foreground'>{l.action}</span>
                </Item>
                <Item label='结果'>
                  <Badge variant={l.success ? 'default' : 'destructive'}>{l.success ? '成功' : '失败'}</Badge>
                </Item>
                <Item label='对象'>
                  {[l.targetType, l.targetName, l.targetId && `#${l.targetId}`].filter(Boolean).join(' · ')}
                </Item>
                <Item label='来源'>{SOURCE_LABELS[l.source] ?? l.source}</Item>
                <Item label='客户端 IP'>{l.ip}</Item>
                <Item label='工作空间'>{l.workspaceId != null ? `#${l.workspaceId}` : ''}</Item>
                <Item label='摘要'>{l.summary}</Item>
              </div>
              <div>
                <div className='mb-1 flex items-center justify-between text-xs text-muted-foreground'>
                  <span>详情</span>
                  <CopyButton text={json} />
                </div>
                <pre className='max-h-[320px] overflow-auto rounded-md bg-muted p-3 text-xs break-words whitespace-pre-wrap'>
                  {json}
                </pre>
              </div>
            </>
          )}
        </DialogBody>
      </DialogContent>
    </Dialog>
  )
}
