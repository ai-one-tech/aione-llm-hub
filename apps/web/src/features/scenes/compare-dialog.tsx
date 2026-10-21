import { useQuery } from '@tanstack/react-query'
import { sceneApi } from '@/api/client'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Dialog, DialogBody, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'

const LABELS: Record<string, string> = {
  promptTemplate: '提示词模板',
  variableDefs: '变量定义',
  params: '调用参数',
  modelId: '模型',
  fallbackModelId: '降级模型',
  timeoutMs: '超时（ms）',
  retryTimes: '重试次数',
}

function show(field: string, v: unknown, modelName: (id?: number | null) => string) {
  if (field === 'modelId' || field === 'fallbackModelId') return modelName(v as number | null)
  if (v == null) return '-'
  if (field === 'promptTemplate') {
    return (v as { role: string; content: string }[]).map((m) => `[${m.role}]\n${m.content}`).join('\n\n')
  }
  return typeof v === 'string' ? v : JSON.stringify(v, null, 2)
}

export function CompareDialog({
  open, sceneId, ids, modelName, onClose,
}: {
  open: boolean
  sceneId: number
  ids: number[]
  modelName: (id?: number | null) => string
  onClose: () => void
}) {
  const [a, b] = ids
  const { data, isLoading } = useQuery({
    queryKey: ['scene-compare', sceneId, a, b],
    queryFn: () => sceneApi.compare(sceneId, a, b),
    enabled: open && ids.length === 2,
  })
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-4xl'>
        <DialogHeader>
          <DialogTitle>
            版本对比{data ? `：v${data.a.versionNo} ↔ v${data.b.versionNo}` : ''}
          </DialogTitle>
        </DialogHeader>
        <DialogBody>
        {isLoading && <p className='text-muted-foreground'>加载中…</p>}
        {data && (
          <div className='space-y-3'>
            {data.diffs.map((d) => (
              <div key={d.field} className={cn('rounded-md border p-3', d.different && 'border-amber-500/60 bg-amber-500/5')}>
                <div className='mb-2 flex items-center gap-2 text-sm font-medium'>
                  {LABELS[d.field] ?? d.field}
                  {d.different ? <Badge variant='destructive'>有差异</Badge> : <Badge variant='outline'>相同</Badge>}
                </div>
                <div className='grid gap-2 md:grid-cols-2'>
                  {[d.a, d.b].map((val, i) => (
                    <pre key={i} className='max-h-60 overflow-auto rounded bg-muted p-2 text-xs whitespace-pre-wrap'>
                      {show(d.field, val, modelName)}
                    </pre>
                  ))}
                </div>
              </div>
            ))}
          </div>
        )}
        </DialogBody>
      </DialogContent>
    </Dialog>
  )
}
