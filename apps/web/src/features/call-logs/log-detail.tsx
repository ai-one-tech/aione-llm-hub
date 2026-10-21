import { useQuery } from '@tanstack/react-query'
import { callLogApi } from '@/api/client'
import { fmtTime } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { StatusBadge } from '@/components/status-badge'

function Block({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className='space-y-1.5'>
      <h4 className='text-sm font-medium'>{title}</h4>
      {children}
    </section>
  )
}

const Pre = ({ children }: { children: React.ReactNode }) => (
  <pre className='max-h-64 overflow-auto rounded-md bg-muted p-3 text-xs break-words whitespace-pre-wrap'>{children}</pre>
)

export function LogDetailSheet({ id, modelName, onClose }: { id: number | null; modelName: (id: number) => string; onClose: () => void }) {
  const { data, isLoading } = useQuery({
    queryKey: ['call-log', id],
    queryFn: () => callLogApi.get(id!),
    enabled: id != null,
  })
  return (
    <Sheet open={id != null} onOpenChange={(o) => !o && onClose()}>
      <SheetContent className='w-full sm:max-w-2xl'>
        <SheetHeader>
          <SheetTitle>调用详情</SheetTitle>
          <SheetDescription className='font-mono'>{data?.traceId}</SheetDescription>
        </SheetHeader>
        <ScrollArea className='h-[calc(100vh-7rem)] px-4'>
          {isLoading && <p className='text-muted-foreground'>加载中…</p>}
          {data && (
            <div className='space-y-5 pb-8'>
              <div className='grid grid-cols-2 gap-x-4 gap-y-2 text-sm'>
                <div>状态：<StatusBadge status={data.status} /></div>
                <div>时间：{fmtTime(data.createdAt)}</div>
                <div>场景编码：<span className='font-mono'>{data.sceneCode}</span> v{data.versionNo}</div>
                <div>模型：{modelName(data.modelId)}{data.fallbackUsed && <Badge variant='outline' className='ms-1'>降级</Badge>}</div>
                <div>入口：{data.entryType === 'openai' ? 'OpenAI 兼容' : '自有入口'}{data.stream ? '（流式）' : ''}</div>
                <div>耗时：{data.latencyMs} ms</div>
                <div>token：{data.promptTokens} 入 / {data.completionTokens} 出{data.usageEstimated ? '（估算）' : ''}</div>
                <div>bizId：{data.bizId || '-'}</div>
              </div>
              {data.errorMsg && <Block title='错误信息'><Pre>{data.errorMsg}</Pre></Block>}
              <Block title='输入变量'><Pre>{JSON.stringify(data.inputVars ?? {}, null, 2)}</Pre></Block>
              <Block title='渲染后的提示词'>
                <Pre>{(data.renderedMessages ?? []).map((m) => `[${m.role}]\n${m.content}`).join('\n\n') || '-'}</Pre>
              </Block>
              <Block title='模型响应'><Pre>{data.response || '-'}</Pre></Block>
            </div>
          )}
        </ScrollArea>
      </SheetContent>
    </Sheet>
  )
}
