import { useState } from 'react'
import { ChevronRight, Download, FlaskConical } from 'lucide-react'
import { toast } from 'sonner'
import { copyText } from '@/lib/clipboard'
import { Link } from '@tanstack/react-router'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { callLogApi, sceneApi } from '@/api/client'
import { fmtCost, fmtTime } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Badge } from '@/components/ui/badge'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { SceneTypeBadge } from '@/features/scenes/scene-type-badge'
import { useWorkspaceId } from '@/hooks/use-workspace'
import { StatusBadge } from '@/components/status-badge'
import { CopyButton, MessageCard, Panel, PanelTabs } from './shared'
import { AddLogToDataset } from '@/features/eval-datasets/add-from-log'
import { SceneConfigSheet } from './scene-config'
import { VersionDialog, type VersionDialogState } from '@/features/scenes/version-dialog'
import { parseClientRequest, toCurl, toHttp } from './export-request'

// 原始内容若是 JSON 则格式化；流式响应（SSE 文本）等非 JSON 原样展示
function pretty(raw?: string) {
  if (!raw) return ''
  try { return JSON.stringify(JSON.parse(raw), null, 2) } catch { return raw }
}

// 请求头 / 响应头：每行 `Key: Value`，按键名排序
function headerText(h?: Record<string, string>) {
  return Object.entries(h ?? {}).sort(([a], [b]) => a.localeCompare(b)).map(([k, v]) => `${k}: ${v}`).join('\n')
}

// clientRequest 为 {path, headers, body} 的 JSON 串，拆开分区展示；解析失败时整体作为 body
function splitClientRequest(raw?: string) {
  if (!raw) return { path: '', headers: '', body: '' }
  try {
    const o = JSON.parse(raw) as { path?: string; headers?: Record<string, string>; body?: unknown }
    const body = typeof o.body === 'string' ? pretty(o.body) : o.body == null ? '' : JSON.stringify(o.body, null, 2)
    return { path: o.path ?? '', headers: headerText(o.headers), body }
  } catch {
    return { path: '', headers: '', body: raw }
  }
}

function Step({ no, title, badges, last, children }: { no: number; title: string; badges?: React.ReactNode; last?: boolean; children: React.ReactNode }) {
  return (
    <li className='relative flex gap-4'>
      <div className='flex flex-col items-center'>
        <span className='flex size-7 shrink-0 items-center justify-center rounded-full bg-primary text-xs font-medium text-primary-foreground'>{no}</span>
        {!last && <span className='mt-1 w-px flex-1 bg-border' />}
      </div>
      <div className='min-w-0 flex-1 space-y-3 pb-8'>
        <div className='flex flex-wrap items-center gap-2'>
          <h4 className='text-sm font-medium'>{title}</h4>
          {badges}
        </div>
        {children}
      </div>
    </li>
  )
}

const Meta = ({ k, children }: { k: string; children: React.ReactNode }) => (
  <div className='text-sm'><span className='text-muted-foreground'>{k}：</span>{children}</div>
)

export function LogDetailSheet({ id, modelName, onClose }: { id: number | null; modelName: (id: number) => string; onClose: () => void }) {
  const { data, isLoading } = useQuery({
    queryKey: ['call-log', id],
    queryFn: () => callLogApi.get(id!),
    enabled: id != null,
  })
  const ws = useWorkspaceId()
  const scenes = useQuery({ queryKey: ['scenes', ws], queryFn: sceneApi.list, enabled: ws != null })
  const sceneType = scenes.data?.find((x) => x.sceneCode === data?.sceneCode)?.taskType
  const [sceneOpen, setSceneOpen] = useState(false)
  const [versionDialog, setVersionDialog] = useState<VersionDialogState | null>(null)
  const qc = useQueryClient()
  // 与 SceneConfigSheet 共用同一 queryKey；仅在编辑弹窗打开时取，用于乐观锁校验
  const versions = useQuery({
    queryKey: ['scene-versions-of-log', data?.sceneId],
    queryFn: () => sceneApi.versions(data!.sceneId),
    enabled: !!versionDialog && data != null,
  })
  const vars = data?.inputVars ?? {}
  const hasVars = Object.keys(vars).length > 0
  const msgs = data?.renderedMessages ?? []
  const clientReq = splitClientRequest(data?.clientRequest)
  const exportReq = parseClientRequest(data?.clientRequest, window.location.origin)
  const doExport = async (fmt: 'curl' | 'http') => {
    if (!exportReq) return
    const ok = await copyText(fmt === 'curl' ? toCurl(exportReq) : toHttp(exportReq))
    if (ok) toast.success(`已复制 ${fmt === 'curl' ? 'curl' : 'HTTP'} 请求（API Key 请替换占位符）`)
    else toast.error('复制失败')
  }
  const debugHint = '本次未开启 debug，未记录'

  return (
    <Sheet open={id != null} onOpenChange={(o) => !o && onClose()}>
      <SheetContent className='w-full sm:max-w-[1000px]'>
        <SheetHeader>
          {data && (
            <div className='absolute end-12 top-3 flex items-center gap-2'>
              <AddLogToDataset logId={data.id} sceneId={data.sceneId} sceneCode={data.sceneCode} />
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button size='sm' variant='outline' disabled={!exportReq} title={exportReq ? undefined : '本次未开启 debug，未记录请求'}><Download />导出</Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align='end'>
                  <DropdownMenuItem onClick={() => doExport('curl')}>导出 curl</DropdownMenuItem>
                  <DropdownMenuItem onClick={() => doExport('http')}>导出 HTTP</DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
              <Button size='sm' variant='outline' asChild>
                <Link to='/playground' search={{ fromLog: data.id }}><FlaskConical />去测试</Link>
              </Button>
            </div>
          )}
          <SheetTitle className='flex items-center gap-2'>调用详情{data && <StatusBadge status={data.status} />}</SheetTitle>
          <SheetDescription className='flex items-center gap-2 font-mono'>{data?.traceId}{data?.traceId && <CopyButton text={data.traceId} />}</SheetDescription>
        </SheetHeader>
        <ScrollArea className='h-[calc(100vh-7rem)] px-4 [&_[data-radix-scroll-area-viewport]>div]:!block'>
          {isLoading && <p className='text-muted-foreground'>加载中…</p>}
          {data && (
            <div className='space-y-5 pb-8'>
              <div className='grid grid-cols-2 gap-px overflow-hidden rounded-md border bg-border sm:grid-cols-4'>
                {[
                  ['开始时间', fmtTime(data.createdAt)],
                  ['结束时间', fmtTime(new Date(new Date(data.createdAt).getTime() + data.latencyMs).toISOString())],
                  ['耗时', <span className='tabular-nums'>{data.latencyMs} ms</span>],
                  ['API 路径', <span className='font-mono text-xs'>{data.apiPath || '-'}</span>],
                  ['入口', <>{data.entryType === 'openai' ? 'OpenAI 兼容' : '自有入口'}{data.stream && <Badge variant='outline' className='ms-1.5'>流式</Badge>}{data.source === 'playground' && <Badge variant='secondary' className='ms-1.5'>测试</Badge>}</>],
                  ['场景', <button type='button' className='group flex items-center gap-1 text-start hover:text-primary' onClick={() => setSceneOpen(true)}><span className='flex flex-col'>{data.sceneName && <span className='flex items-center gap-1.5 font-sans'>{sceneType && <SceneTypeBadge type={sceneType} className='px-1.5 py-0 text-[10px]' />}{data.sceneName}</span>}<span className='font-mono text-xs font-normal text-muted-foreground'>{data.sceneCode}@v{data.versionNo}</span></span><ChevronRight className='size-4 text-muted-foreground group-hover:text-primary' /></button>],
                  ['token（入 / 出）', <span className='tabular-nums'>{data.promptTokens} / {data.completionTokens}{data.usageEstimated && <span className='ms-1 text-xs text-muted-foreground' title='上游未返回 usage，为估算值'>≈ 估算</span>}</span>],
                  ['缓存（命中 / 创建）', <span className='tabular-nums'>{data.cachedTokens} / {data.cacheWriteTokens}</span>],
                  ['费用', <span className='tabular-nums' title={`单价快照（元/百万 token）：输入 ${data.price.input} · 输出 ${data.price.output} · 缓存命中 ${data.price.cacheHit} · 缓存创建 ${data.price.cacheWrite}`}>¥{fmtCost(data.cost)}<span className='mt-0.5 block text-xs font-normal text-muted-foreground'>¥/百万 token：入 {data.price.input} / 出 {data.price.output} · 缓存 {data.price.cacheHit} / {data.price.cacheWrite}</span></span>],
                  ['来源 IP', <span className='font-mono text-xs'>{data.clientIp || '-'}</span>],
                  ['虚拟密钥', <><div>{data.apiKeyName || <span className='text-muted-foreground'>（已删除）</span>}</div><div className='font-mono text-xs text-muted-foreground'>{data.apiKeyMasked || '-'}</div></>],
                ].map(([k, v], i) => (
                  <div key={i} className='bg-background px-3 py-2.5'>
                    <div className='text-xs text-muted-foreground'>{k}</div>
                    <div className='mt-0.5 text-sm font-medium break-all'>{v}</div>
                  </div>
                ))}
              </div>

              {data.errorMsg && (
                <div className='rounded-md border border-destructive/40 bg-destructive/5 p-3 text-sm text-destructive'>
                  <div className='mb-1 font-medium'>错误信息</div>
                  <div className='break-words whitespace-pre-wrap'>{data.errorMsg}</div>
                </div>
              )}

              <ol>
                <Step no={1} title='客户端请求' badges={<Badge variant='outline'>{data.entryType === 'openai' ? 'OpenAI 兼容' : '自有入口'}{data.stream ? ' · 流式' : ''}</Badge>}>
                  <div className='grid grid-cols-2 gap-x-4 gap-y-1'>
                    <Meta k='sceneCode'><span className='font-mono'>{data.sceneCode}</span></Meta>
                    <Meta k='API 路径'><span className='font-mono'>{data.apiPath || '-'}</span></Meta>
                    <Meta k='虚拟密钥'>{data.apiKeyName || '-'} <span className='font-mono text-xs text-muted-foreground'>{data.apiKeyMasked}</span></Meta>
                    <Meta k='bizId'>{data.bizId || '-'}</Meta>
                    <Meta k='来源 IP'><span className='font-mono'>{data.clientIp || '-'}</span></Meta>
                  </div>
                  <PanelTabs defaultKey='body' tabs={[
                    { key: 'path', label: '请求地址', text: clientReq.path, empty: `${debugHint}请求地址` },
                    { key: 'headers', label: '请求头', text: clientReq.headers, empty: `${debugHint}请求头` },
                    { key: 'body', label: '请求体', text: clientReq.body, empty: `${debugHint}请求体` },
                    { key: 'vars', label: '输入变量', text: hasVars ? JSON.stringify(vars, null, 2) : '', empty: '未使用模板变量（未传变量，或消息原样透传给上游）' },
                  ]} />
                </Step>

                <Step no={2} title='LLM Hub 处理' badges={<Badge variant='outline'>场景 v{data.versionNo}</Badge>}>
                  <div className='space-y-1.5'>
                    <div className='text-xs text-muted-foreground'>渲染后的提示词（{msgs.length} 条消息）</div>
                    {msgs.length === 0 && <div className='rounded-md bg-muted/50 p-3 text-xs text-muted-foreground'>-</div>}
                    {msgs.map((m, i) => <MessageCard key={i} role={m.role ?? ''} content={m.content ?? ''} />)}
                  </div>
                </Step>

                <Step no={3} title='调用上游' badges={<>
                  <Badge variant='outline'>{modelName(data.modelId)}</Badge>
                  {data.fallbackUsed && <Badge variant='outline'>已降级</Badge>}
                </>}>
                  <PanelTabs defaultKey='reqBody' tabs={[
                    { key: 'reqPath', label: '请求地址', text: data.rawRequestPath, empty: `${debugHint}请求地址` },
                    { key: 'reqHeaders', label: '请求头', text: headerText(data.rawRequestHeaders), empty: `${debugHint}请求头` },
                    { key: 'reqBody', label: '请求体', text: pretty(data.rawRequest), empty: `${debugHint}请求体` },
                    { key: 'status', label: '响应状态码', text: data.rawResponseStatus ? String(data.rawResponseStatus) : '', empty: `${debugHint}响应状态码` },
                    { key: 'resHeaders', label: '响应头', text: headerText(data.rawResponseHeaders), empty: `${debugHint}响应头` },
                    { key: 'resBody', label: '响应体', text: pretty(data.rawResponse), empty: `${debugHint}响应体` },
                  ]} />
                </Step>

                <Step no={4} title='返回客户端' last badges={<StatusBadge status={data.status} />}>
                  <div className='grid grid-cols-2 gap-x-4 gap-y-1'>
                    <Meta k='耗时'>{data.latencyMs} ms</Meta>
                    <Meta k='token'>{data.promptTokens} 入 / {data.completionTokens} 出{data.usageEstimated ? '（估算）' : ''}</Meta>
                    <Meta k='费用'>¥{fmtCost(data.cost)}</Meta>
                  </div>
                  <Panel label='模型响应' text={data.response} />
                </Step>
              </ol>
            </div>
          )}
        </ScrollArea>
        {data && <SceneConfigSheet open={sceneOpen} onClose={() => setSceneOpen(false)} sceneId={data.sceneId} versionId={data.sceneVersionId} sceneCode={data.sceneCode} modelName={modelName} onEdit={(v) => { setSceneOpen(false); setVersionDialog({ mode: 'edit', base: v }) }} />}
        {data && (
          <VersionDialog
            sceneId={data.sceneId}
            taskType={sceneType ?? 'chat'}
            latestVersionId={versions.data ? (versions.data[0]?.id ?? 0) : undefined}
            state={versionDialog}
            onClose={() => setVersionDialog(null)}
            onSaved={() => {
              qc.invalidateQueries({ queryKey: ['scene-versions-of-log', data.sceneId] })
              qc.invalidateQueries({ queryKey: ['scenes', ws] })
            }}
          />
        )}
      </SheetContent>
    </Sheet>
  )
}
