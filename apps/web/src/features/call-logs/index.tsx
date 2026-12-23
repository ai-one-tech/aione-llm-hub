import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { RotateCcw, Search as SearchIcon } from 'lucide-react'
import { apiKeyApi, callLogApi, modelApi, sceneApi } from '@/api/client'
import type { CallLogItem, CallLogQuery } from '@/api/types'
import { useWorkspaceId } from '@/hooks/use-workspace'
import { fmtCost, fmtNum, fmtTime, fmtTokens } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Field } from '@/components/form-field'
import { SearchSelect } from '@/components/search-select'
import { PageShell } from '@/components/page-shell'
import { TableScroll } from '@/components/table-scroll'
import { StatusBadge } from '@/components/status-badge'
import { SceneTypeBadge } from '@/features/scenes/scene-type-badge'
import { WorkspaceGate } from '@/components/workspace-gate'
import { LogDetailSheet } from './log-detail'

const ALL = '__all__'
const PAGE_SIZE_OPTIONS = [50, 100, 200, 300, 500]

type Filters = {
  sceneCode: string; versionId: string; modelId: string; status: string; source: string
  apiKeyId: string; clientIp: string; traceId: string; bizId: string; from: string; to: string
}
const EMPTY: Filters = { sceneCode: '', versionId: '', modelId: '', status: ALL, source: ALL, apiKeyId: '', clientIp: '', traceId: '', bizId: '', from: '', to: '' }

// datetime-local（本地时区）→ RFC3339
const iso = (s: string) => (s ? new Date(s).toISOString() : undefined)

export function CallLogs({ initial: init = {} }: { initial?: Partial<Filters> }) {
  const ws = useWorkspaceId()
  // 从其他页面（调试台、用量统计）带筛选条件进入时直接按其查询；路由以 key 保证参数变化时重新初始化
  const initial: Filters = { ...EMPTY, ...Object.fromEntries(Object.entries(init).filter(([, v]) => v)) }
  const [draft, setDraft] = useState<Filters>(initial)
  const [applied, setApplied] = useState<Filters>(initial)
  const [page, setPage] = useState(1)

  const [pageSize, setPageSize] = useState(PAGE_SIZE_OPTIONS[0])
  const [detailId, setDetailId] = useState<number | null>(null)

  const query: CallLogQuery = {
    sceneCode: applied.sceneCode || undefined,
    versionId: applied.versionId ? Number(applied.versionId) : undefined,
    modelId: applied.modelId ? Number(applied.modelId) : undefined,
    status: applied.status === ALL ? undefined : applied.status,
    source: applied.source === ALL ? undefined : applied.source,
    apiKeyId: applied.apiKeyId ? Number(applied.apiKeyId) : undefined,
    clientIp: applied.clientIp || undefined,
    traceId: applied.traceId || undefined,
    bizId: applied.bizId || undefined,
    from: iso(applied.from),
    to: iso(applied.to),
    page,
    pageSize,
  }
  const { data, isLoading, isFetching, refetch } = useQuery({
    queryKey: ['call-logs', ws, query],
    queryFn: () => callLogApi.search(query),
    enabled: ws != null,
    staleTime: 0, // 日志是实时增长的数据，不走全局 10s 缓存
    refetchOnMount: 'always',
  })
  const models = useQuery({ queryKey: ['models', ws], queryFn: () => modelApi.list() })
  const scenes = useQuery({ queryKey: ['scenes', ws], queryFn: sceneApi.list, enabled: ws != null })
  const apiKeys = useQuery({ queryKey: ['api-keys', ws], queryFn: apiKeyApi.list, enabled: ws != null })
  const sceneName = (code: string) => scenes.data?.find((x) => x.sceneCode === code)?.name
  const sceneType = (code: string) => scenes.data?.find((x) => x.sceneCode === code)?.taskType
  const modelName = (id: number) => models.data?.find((m) => m.id === id)?.name ?? `#${id}`

  const totalPages = Math.max(1, Math.ceil((data?.total ?? 0) / pageSize))
  const set = (patch: Partial<Filters>) => setDraft((d) => ({ ...d, ...patch }))
  const search = () => { setApplied(draft); setPage(1); refetch() }
  const reset = () => { setDraft(EMPTY); setApplied(EMPTY); setPage(1) }

  return (
    <PageShell title='请求日志' description='时间跨度最大 30 天；日志按保留期自动清理。' fixed>
      <WorkspaceGate>
        <div className='mb-4 grid shrink-0 gap-3 rounded-md border p-4 sm:grid-cols-2 lg:grid-cols-4'>
          <Field label='开始时间'><Input type='datetime-local' value={draft.from} onChange={(e) => set({ from: e.target.value })} /></Field>
          <Field label='结束时间'><Input type='datetime-local' value={draft.to} onChange={(e) => set({ to: e.target.value })} /></Field>
          <Field label='场景'>
            <SearchSelect
              value={draft.sceneCode}
              onChange={(v) => set({ sceneCode: v })}
              allLabel='全部'
              placeholder='搜索场景名称或编码'
              options={(scenes.data ?? []).map((x) => ({ value: x.sceneCode, label: x.name, hint: x.sceneCode, tag: <SceneTypeBadge type={x.taskType} /> }))}
            />
          </Field>
          <Field label='版本 ID'>
            <Input type='number' min={1} placeholder='Scene 版本 ID' value={draft.versionId} onChange={(e) => set({ versionId: e.target.value })} />
          </Field>
          <Field label='模型'>
            <SearchSelect
              value={draft.modelId}
              onChange={(v) => set({ modelId: v })}
              allLabel='全部'
              placeholder='搜索模型名称'
              options={(models.data ?? []).map((m) => ({ value: String(m.id), label: m.name }))}
            />
          </Field>
          <Field label='状态'>
            <Select value={draft.status} onValueChange={(v) => set({ status: v })}>
              <SelectTrigger className='w-full'><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={ALL}>全部</SelectItem>
                <SelectItem value='success'>成功</SelectItem>
                <SelectItem value='failed'>失败</SelectItem>
                <SelectItem value='interrupted'>中断</SelectItem>
              </SelectContent>
            </Select>
          </Field>
          <Field label='来源'>
            <Select value={draft.source} onValueChange={(v) => set({ source: v })}>
              <SelectTrigger className='w-full'><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={ALL}>全部</SelectItem>
                <SelectItem value='api'>业务调用</SelectItem>
                <SelectItem value='playground'>调试台</SelectItem>
              </SelectContent>
            </Select>
          </Field>
          <Field label='虚拟密钥'>
            <SearchSelect
              value={draft.apiKeyId}
              onChange={(v) => set({ apiKeyId: v })}
              allLabel='全部'
              placeholder='搜索 Key 备注'
              options={(apiKeys.data ?? []).map((k) => ({ value: String(k.id), label: k.name, hint: k.keyMasked }))}
            />
          </Field>
          <Field label='来源 IP'><Input value={draft.clientIp} onChange={(e) => set({ clientIp: e.target.value })} placeholder='精确匹配' /></Field>
          <Field label='traceId'><Input value={draft.traceId} onChange={(e) => set({ traceId: e.target.value })} /></Field>
          <Field label='bizId'><Input value={draft.bizId} onChange={(e) => set({ bizId: e.target.value })} /></Field>
          <div className='flex items-end gap-2'>
            <Button onClick={search}><SearchIcon />查询</Button>
            <Button variant='outline' onClick={reset}><RotateCcw />重置</Button>
          </div>
        </div>

        <TableScroll>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>时间 / traceId</TableHead>
<TableHead>场景 / bizId</TableHead>
<TableHead>虚拟密钥</TableHead>
<TableHead>来源 IP</TableHead>
<TableHead>模型 / 入口</TableHead>
<TableHead>状态</TableHead>
<TableHead className='text-end'>token（入/出）</TableHead>
<TableHead className='text-end'>费用（元）</TableHead>
<TableHead className='text-end'>耗时</TableHead>
</TableRow>
            </TableHeader>
            <TableBody>
              {isLoading && <TableRow><TableCell colSpan={9} className='h-24 text-center text-muted-foreground'>加载中…</TableCell></TableRow>}
              {data?.items.length === 0 && <TableRow><TableCell colSpan={9} className='h-24 text-center text-muted-foreground'>没有符合条件的日志</TableCell></TableRow>}
              {data?.items.map((l: CallLogItem) => (
                <TableRow key={l.id} className='cursor-pointer' onClick={() => setDetailId(l.id)}>
                  <TableCell className='whitespace-nowrap'>
                    <div className='text-sm'>{fmtTime(l.createdAt)}</div>
                    <div className='font-mono text-xs text-muted-foreground'>{l.traceId}</div>
                  </TableCell>
                  <TableCell className='whitespace-nowrap'>
                    <div className='flex items-center gap-1.5 text-sm'>
                      {sceneType(l.sceneCode) && <SceneTypeBadge type={sceneType(l.sceneCode)!} className='px-1.5 py-0 text-[10px]' />}
                      {sceneName(l.sceneCode) ?? '-'}
                    </div>
                    <div className='text-xs'><span className='font-mono'>{l.sceneCode}</span> <span className='text-muted-foreground'>v{l.versionNo}</span></div>
                    {l.bizId && <div className='text-xs text-muted-foreground'>bizId: {l.bizId}</div>}
                  </TableCell>
                  <TableCell className='whitespace-nowrap'>
                    <div className='text-sm'>{l.apiKeyName || <span className='text-muted-foreground'>（已删除）</span>}</div>
                    <div className='font-mono text-xs text-muted-foreground'>{l.apiKeyMasked || '-'}</div>
                  </TableCell>
                  <TableCell className='whitespace-nowrap font-mono text-xs'>{l.clientIp || <span className='text-muted-foreground'>-</span>}</TableCell>
                  <TableCell className='whitespace-nowrap'>
                    <div>{modelName(l.modelId)}{l.fallbackUsed && <Badge variant='outline' className='ms-1'>降级</Badge>}</div>
                    <div className='text-xs text-muted-foreground'>{l.entryType === 'openai' ? 'OpenAI' : '自有'}{l.stream && ' · 流式'}{l.source === 'playground' && <Badge variant='secondary' className='ms-1'>测试</Badge>}</div>
                  </TableCell>
                  <TableCell><StatusBadge status={l.status} /></TableCell>
                  <TableCell className='text-end tabular-nums' title={`${fmtNum(l.promptTokens)} / ${fmtNum(l.completionTokens)}`}>
                    {fmtTokens(l.promptTokens)} / {fmtTokens(l.completionTokens)}{l.usageEstimated && <span className='ms-1 text-xs text-muted-foreground' title='上游未返回 usage，为估算值'>≈</span>}
                  </TableCell>
                  <TableCell className='text-end tabular-nums'>{fmtCost(l.cost)}</TableCell>
                  <TableCell className='text-end tabular-nums'>{l.latencyMs} ms</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableScroll>

        <div className='mt-4 flex shrink-0 items-center justify-between text-sm text-muted-foreground'>
          <span>共 {data?.total ?? 0} 条{isFetching && !isLoading ? '（刷新中…）' : ''}</span>
          <div className='flex items-center gap-2'>
            <span>每页</span>
            <Select value={String(pageSize)} onValueChange={(v) => { setPageSize(Number(v)); setPage(1) }}>
              <SelectTrigger size='sm' className='w-20'><SelectValue /></SelectTrigger>
              <SelectContent>
                {PAGE_SIZE_OPTIONS.map((n) => <SelectItem key={n} value={String(n)}>{n}</SelectItem>)}
              </SelectContent>
            </Select>
            <span>条</span>
            <Button size='sm' variant='outline' onClick={() => refetch()}>刷新</Button>
            <Button size='sm' variant='outline' disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>上一页</Button>
            <span>{page} / {totalPages}</span>
            <Button size='sm' variant='outline' disabled={page >= totalPages} onClick={() => setPage((p) => p + 1)}>下一页</Button>
          </div>
        </div>

        <LogDetailSheet id={detailId} modelName={modelName} onClose={() => setDetailId(null)} />
      </WorkspaceGate>
    </PageShell>
  )
}
