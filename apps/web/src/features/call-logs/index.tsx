import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { RotateCcw, Search as SearchIcon } from 'lucide-react'
import { callLogApi, modelApi } from '@/api/client'
import type { CallLogItem, CallLogQuery } from '@/api/types'
import { useWorkspaceId } from '@/hooks/use-workspace'
import { fmtTime } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Field } from '@/components/form-field'
import { PageShell } from '@/components/page-shell'
import { StatusBadge } from '@/components/status-badge'
import { WorkspaceGate } from '@/components/workspace-gate'
import { LogDetailSheet } from './log-detail'

const ALL = '__all__'
const PAGE_SIZE = 20

type Filters = { sceneCode: string; status: string; entryType: string; traceId: string; bizId: string; from: string; to: string }
const EMPTY: Filters = { sceneCode: '', status: ALL, entryType: ALL, traceId: '', bizId: '', from: '', to: '' }

// datetime-local（本地时区）→ RFC3339
const iso = (s: string) => (s ? new Date(s).toISOString() : undefined)

export function CallLogs() {
  const ws = useWorkspaceId()
  const [draft, setDraft] = useState<Filters>(EMPTY)
  const [applied, setApplied] = useState<Filters>(EMPTY)
  const [page, setPage] = useState(1)
  const [detailId, setDetailId] = useState<number | null>(null)

  const query: CallLogQuery = {
    sceneCode: applied.sceneCode || undefined,
    status: applied.status === ALL ? undefined : applied.status,
    entryType: applied.entryType === ALL ? undefined : applied.entryType,
    traceId: applied.traceId || undefined,
    bizId: applied.bizId || undefined,
    from: iso(applied.from),
    to: iso(applied.to),
    page,
    pageSize: PAGE_SIZE,
  }
  const { data, isLoading, isFetching, refetch } = useQuery({
    queryKey: ['call-logs', ws, query],
    queryFn: () => callLogApi.search(query),
    enabled: ws != null,
  })
  const models = useQuery({ queryKey: ['models'], queryFn: () => modelApi.list() })
  const modelName = (id: number) => models.data?.find((m) => m.id === id)?.name ?? `#${id}`

  const totalPages = Math.max(1, Math.ceil((data?.total ?? 0) / PAGE_SIZE))
  const set = (patch: Partial<Filters>) => setDraft((d) => ({ ...d, ...patch }))
  const search = () => { setApplied(draft); setPage(1) }
  const reset = () => { setDraft(EMPTY); setApplied(EMPTY); setPage(1) }

  return (
    <PageShell title='调用日志' description='默认展示最近 24 小时，时间跨度最大 30 天；日志按保留期自动清理。'>
      <WorkspaceGate>
        <div className='mb-4 grid gap-3 rounded-md border p-4 sm:grid-cols-2 lg:grid-cols-4'>
          <Field label='开始时间'><Input type='datetime-local' value={draft.from} onChange={(e) => set({ from: e.target.value })} /></Field>
          <Field label='结束时间'><Input type='datetime-local' value={draft.to} onChange={(e) => set({ to: e.target.value })} /></Field>
          <Field label='sceneCode'><Input value={draft.sceneCode} onChange={(e) => set({ sceneCode: e.target.value })} /></Field>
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
          <Field label='入口'>
            <Select value={draft.entryType} onValueChange={(v) => set({ entryType: v })}>
              <SelectTrigger className='w-full'><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={ALL}>全部</SelectItem>
                <SelectItem value='invoke'>自有入口</SelectItem>
                <SelectItem value='openai'>OpenAI 兼容</SelectItem>
              </SelectContent>
            </Select>
          </Field>
          <Field label='traceId'><Input value={draft.traceId} onChange={(e) => set({ traceId: e.target.value })} /></Field>
          <Field label='bizId'><Input value={draft.bizId} onChange={(e) => set({ bizId: e.target.value })} /></Field>
          <div className='flex items-end gap-2'>
            <Button onClick={search}><SearchIcon />查询</Button>
            <Button variant='outline' onClick={reset}><RotateCcw />重置</Button>
          </div>
        </div>

        <div className='rounded-md border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>时间</TableHead>
                <TableHead>场景编码 / 版本</TableHead>
                <TableHead>模型</TableHead>
                <TableHead>入口</TableHead>
                <TableHead>状态</TableHead>
                <TableHead className='text-end'>token（入/出）</TableHead>
                <TableHead className='text-end'>耗时</TableHead>
                <TableHead>traceId</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {isLoading && <TableRow><TableCell colSpan={8} className='h-24 text-center text-muted-foreground'>加载中…</TableCell></TableRow>}
              {data?.items.length === 0 && <TableRow><TableCell colSpan={8} className='h-24 text-center text-muted-foreground'>没有符合条件的日志</TableCell></TableRow>}
              {data?.items.map((l: CallLogItem) => (
                <TableRow key={l.id} className='cursor-pointer' onClick={() => setDetailId(l.id)}>
                  <TableCell className='whitespace-nowrap text-sm'>{fmtTime(l.createdAt)}</TableCell>
                  <TableCell className='whitespace-nowrap'><span className='font-mono text-sm'>{l.sceneCode}</span> <span className='text-muted-foreground'>v{l.versionNo}</span></TableCell>
                  <TableCell>{modelName(l.modelId)}{l.fallbackUsed && <Badge variant='outline' className='ms-1'>降级</Badge>}</TableCell>
                  <TableCell>{l.entryType === 'openai' ? 'OpenAI' : '自有'}{l.stream && <span className='ms-1 text-xs text-muted-foreground'>流式</span>}</TableCell>
                  <TableCell><StatusBadge status={l.status} /></TableCell>
                  <TableCell className='text-end tabular-nums'>
                    {l.promptTokens} / {l.completionTokens}{l.usageEstimated && <span className='ms-1 text-xs text-muted-foreground' title='上游未返回 usage，为估算值'>≈</span>}
                  </TableCell>
                  <TableCell className='text-end tabular-nums'>{l.latencyMs} ms</TableCell>
                  <TableCell className='font-mono text-xs'>{l.traceId}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>

        <div className='mt-4 flex items-center justify-between text-sm text-muted-foreground'>
          <span>共 {data?.total ?? 0} 条{isFetching && !isLoading ? '（刷新中…）' : ''}</span>
          <div className='flex items-center gap-2'>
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
