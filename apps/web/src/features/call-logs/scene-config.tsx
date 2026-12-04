import { Pencil } from 'lucide-react'
import { useQuery } from '@tanstack/react-query'
import type { SceneVersion } from '@/api/types'
import { Button } from '@/components/ui/button'
import { modelApi, providerApi, sceneApi } from '@/api/client'
import { fmtTime } from '@/lib/format'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { StatusBadge } from '@/components/status-badge'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { PARAM_DESC } from '@/features/scenes/version-dialog'
import { MessageCard } from './shared'
import { useWorkspaceId } from '@/hooks/use-workspace'

const Item = ({ k, children }: { k: string; children: React.ReactNode }) => (
  <div className='bg-background px-3 py-2.5'>
    <div className='text-xs text-muted-foreground'>{k}</div>
    <div className='mt-0.5 text-sm font-medium break-all'>{children}</div>
  </div>
)

const Title = ({ children }: { children: React.ReactNode }) => <h4 className='text-sm font-medium'>{children}</h4>

// 展示该次调用实际使用的场景版本配置（按日志记录的 sceneVersionId 取，而非当前生效版本）
export function SceneConfigSheet({ open, onClose, sceneId, versionId, sceneCode, modelName, onEdit }: {
  open: boolean; onClose: () => void; sceneId: number; versionId: number; sceneCode: string; modelName: (id: number) => string
  /** 传入则在右上角显示「编辑」按钮；调用方负责关闭本弹窗并打开编辑弹窗 */
  onEdit?: (v: SceneVersion) => void
}) {
  const { data: versions, isLoading } = useQuery({
    queryKey: ['scene-versions-of-log', sceneId],
    queryFn: () => sceneApi.versions(sceneId),
    enabled: open,
  })
  const ws = useWorkspaceId()
  const models = useQuery({ queryKey: ['models', ws], queryFn: () => modelApi.list(), enabled: open })
  const providers = useQuery({ queryKey: ['providers', ws], queryFn: () => providerApi.list(), enabled: open })
  // 模型 + 其所属供应商
  const modelInfo = (id: number) => {
    const p = providers.data?.find((x) => x.id === models.data?.find((m) => m.id === id)?.providerId)
    return (
      <>
        <div>{modelName(id)}</div>
        <div className='mt-0.5 text-xs font-normal text-muted-foreground'>
          {p ? <>供应商：{p.name}（{p.type}）</> : '供应商：-'}
        </div>
        {p && <div className='font-mono text-xs font-normal text-muted-foreground'>{p.baseUrl}</div>}
      </>
    )
  }
  const v = versions?.find((x) => x.id === versionId)
  const defs = v?.variableDefs ?? []
  const params = Object.entries(v?.params ?? {})

  return (
    <Sheet open={open} onOpenChange={(o) => !o && onClose()}>
      <SheetContent className='w-full sm:max-w-[800px]'>
        <SheetHeader>
          <SheetTitle className='flex items-center gap-2 pe-10'>
            场景配置{v && <StatusBadge status={v.status} />}
            {v && onEdit && (
              <Button variant='outline' size='sm' className='ms-auto' onClick={() => onEdit(v)}><Pencil />编辑</Button>
            )}
          </SheetTitle>
          <SheetDescription><span className='font-mono'>{sceneCode}</span>@{v && `v${v.versionNo}`}</SheetDescription>
        </SheetHeader>
        <ScrollArea className='h-[calc(100vh-7rem)] px-4'>
          {isLoading && <p className='text-muted-foreground'>加载中…</p>}
          {!isLoading && !v && <p className='text-muted-foreground'>该版本已不存在</p>}
          {v && (
            <div className='space-y-5 pb-8'>
              <div className='grid grid-cols-2 gap-px overflow-hidden rounded-md border bg-border'>
                <Item k='主模型'>{modelInfo(v.modelId)}</Item>
                <Item k='降级模型'>{v.fallbackModelId ? modelInfo(v.fallbackModelId) : '-'}</Item>
                <Item k='超时'>{v.timeoutMs} ms</Item>
                <Item k='重试次数'>{v.retryTimes}</Item>
                <Item k='创建时间'>{fmtTime(v.createdAt)}</Item>
                <Item k='创建人'>{v.createdBy || '-'}</Item>
                <Item k='版本备注'>{v.remark || '-'}</Item>
              </div>

              <section className='space-y-2'>
                <Title>提示词模板（{v.promptTemplate.length} 条）</Title>
                {v.promptTemplate.map((m, i) => <MessageCard key={i} role={m.role} content={m.content} />)}
              </section>

              <section className='space-y-2'>
                <Title>变量定义（{defs.length}）</Title>
                {defs.length === 0
                  ? <div className='rounded-md bg-muted/50 p-3 text-xs text-muted-foreground'>无变量</div>
                  : (
                    <div className='rounded-md border'>
                      <Table>
                        <TableHeader>
                          <TableRow><TableHead className='w-36'>名称</TableHead><TableHead className='w-16'>必填</TableHead><TableHead className='w-28'>默认值</TableHead><TableHead>说明</TableHead></TableRow>
                        </TableHeader>
                        <TableBody>
                          {defs.map((d) => (
                            <TableRow key={d.name}>
                              <TableCell className='font-mono text-sm'>{d.name}</TableCell>
                              <TableCell className='text-sm'>{d.required ? '是' : '否'}</TableCell>
                              <TableCell className='font-mono text-sm break-all'>{d.default || '-'}</TableCell>
                              <TableCell className='text-sm whitespace-normal text-muted-foreground'>{d.description || '-'}</TableCell>
                            </TableRow>
                          ))}
                        </TableBody>
                      </Table>
                    </div>
                  )}
              </section>

              <section className='space-y-2'>
                <Title>调用参数（{params.length}）</Title>
                {params.length === 0
                  ? <div className='rounded-md bg-muted/50 p-3 text-xs text-muted-foreground'>无额外参数</div>
                  : (
                    <div className='rounded-md border'>
                      <Table>
                        <TableHeader>
                          <TableRow><TableHead className='w-40'>名称</TableHead><TableHead className='w-28'>值</TableHead><TableHead>描述</TableHead></TableRow>
                        </TableHeader>
                        <TableBody>
                          {params.map(([k, val]) => (
                            <TableRow key={k}>
                              <TableCell className='font-mono text-sm'>{k}</TableCell>
                              <TableCell className='font-mono text-sm break-all'>{typeof val === 'string' ? val : JSON.stringify(val)}</TableCell>
                              <TableCell className='text-sm whitespace-normal text-muted-foreground'>{PARAM_DESC[k] ?? '自定义参数'}</TableCell>
                            </TableRow>
                          ))}
                        </TableBody>
                      </Table>
                    </div>
                  )}
              </section>
            </div>
          )}
        </ScrollArea>
      </SheetContent>
    </Sheet>
  )
}
