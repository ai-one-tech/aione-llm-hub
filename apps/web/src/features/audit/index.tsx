import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { RotateCcw, Search as SearchIcon } from 'lucide-react'
import { auditApi } from '@/api/client'
import type { AuditLog, AuditLogQuery } from '@/api/types'
import { fmtTime } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Field } from '@/components/form-field'
import { PageShell } from '@/components/page-shell'
import { TableScroll } from '@/components/table-scroll'
import { ACTION_GROUPS, SOURCE_LABELS, actionLabel } from './actions'
import { AuditDetailDialog } from './detail-dialog'

const ALL = '__all__'
const PAGE_SIZE_OPTIONS = [20, 50, 100, 200]

type Filters = { operator: string; action: string; source: string; success: string; keyword: string; from: string; to: string }
const EMPTY: Filters = { operator: '', action: ALL, source: ALL, success: ALL, keyword: '', from: '', to: '' }

// datetime-local（本地时区）→ RFC3339
const iso = (s: string) => (s ? new Date(s).toISOString() : undefined)

export function AuditLogs() {
  const [draft, setDraft] = useState<Filters>(EMPTY)
  const [applied, setApplied] = useState<Filters>(EMPTY)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(PAGE_SIZE_OPTIONS[0])
  const [detailId, setDetailId] = useState<number | null>(null)

  const query: AuditLogQuery = {
    operator: applied.operator.trim() || undefined,
    action: applied.action === ALL ? undefined : applied.action,
    source: applied.source === ALL ? undefined : applied.source,
    success: applied.success === ALL ? undefined : applied.success === 'true',
    keyword: applied.keyword.trim() || undefined,
    from: iso(applied.from),
    to: iso(applied.to),
    page,
    pageSize,
  }
  const { data, isLoading, isFetching, isError, refetch } = useQuery({
    queryKey: ['audit-logs', query],
    queryFn: () => auditApi.list(query),
    staleTime: 0, // 审计记录实时增长，不走全局缓存
    refetchOnMount: 'always',
  })

  const totalPages = Math.max(1, Math.ceil((data?.total ?? 0) / pageSize))
  const set = (patch: Partial<Filters>) => setDraft((d) => ({ ...d, ...patch }))
  const search = () => { setApplied(draft); setPage(1); refetch() }
  const reset = () => { setDraft(EMPTY); setApplied(EMPTY); setPage(1) }

  return (
    <PageShell title='审计' description='记录管理端的登录、账号与配置变更等写操作，仅超级管理员可查看；记录只增不改，按保留期限自动清理。' fixed>
      <div className='mb-4 grid shrink-0 gap-3 rounded-md border p-4 sm:grid-cols-2 lg:grid-cols-4'>
        <Field label='开始时间'><Input type='datetime-local' value={draft.from} onChange={(e) => set({ from: e.target.value })} /></Field>
        <Field label='结束时间'><Input type='datetime-local' value={draft.to} onChange={(e) => set({ to: e.target.value })} /></Field>
        <Field label='操作人'><Input value={draft.operator} onChange={(e) => set({ operator: e.target.value })} placeholder='账号名（精确匹配）' /></Field>
        <Field label='动作类别'>
          <Select value={draft.action} onValueChange={(v) => set({ action: v })}>
            <SelectTrigger className='w-full'><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value={ALL}>全部</SelectItem>
              {ACTION_GROUPS.map((g) => <SelectItem key={g.value} value={g.value}>{g.label}</SelectItem>)}
            </SelectContent>
          </Select>
        </Field>
        <Field label='来源'>
          <Select value={draft.source} onValueChange={(v) => set({ source: v })}>
            <SelectTrigger className='w-full'><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value={ALL}>全部</SelectItem>
              {Object.entries(SOURCE_LABELS).map(([v, l]) => <SelectItem key={v} value={v}>{l}</SelectItem>)}
            </SelectContent>
          </Select>
        </Field>
        <Field label='结果'>
          <Select value={draft.success} onValueChange={(v) => set({ success: v })}>
            <SelectTrigger className='w-full'><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value={ALL}>全部</SelectItem>
              <SelectItem value='true'>成功</SelectItem>
              <SelectItem value='false'>失败</SelectItem>
            </SelectContent>
          </Select>
        </Field>
        <Field label='关键字'><Input value={draft.keyword} onChange={(e) => set({ keyword: e.target.value })} placeholder='摘要 / 对象名称' onKeyDown={(e) => e.key === 'Enter' && search()} /></Field>
        <div className='flex items-end gap-2'>
          <Button onClick={search}><SearchIcon />查询</Button>
          <Button variant='outline' onClick={reset}><RotateCcw />重置</Button>
        </div>
      </div>

      <TableScroll>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>时间</TableHead>
              <TableHead>操作人</TableHead>
              <TableHead>动作</TableHead>
              <TableHead>对象</TableHead>
              <TableHead>摘要</TableHead>
              <TableHead>来源 / IP</TableHead>
              <TableHead>结果</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {isLoading && <TableRow><TableCell colSpan={7} className='h-24 text-center text-muted-foreground'>加载中…</TableCell></TableRow>}
            {isError && <TableRow><TableCell colSpan={7} className='h-24 text-center text-destructive'>加载失败，请稍后重试</TableCell></TableRow>}
            {data?.items.length === 0 && <TableRow><TableCell colSpan={7} className='h-24 text-center text-muted-foreground'>没有符合条件的审计记录</TableCell></TableRow>}
            {data?.items.map((l: AuditLog) => (
              <TableRow key={l.id} className='cursor-pointer' onClick={() => setDetailId(l.id)}>
                <TableCell className='whitespace-nowrap text-sm'>{fmtTime(l.createdAt)}</TableCell>
                <TableCell className='whitespace-nowrap'>{l.operator}</TableCell>
                <TableCell className='whitespace-nowrap'>
                  <div className='text-sm'>{actionLabel(l.action)}</div>
                  <div className='font-mono text-xs text-muted-foreground'>{l.action}</div>
                </TableCell>
                <TableCell className='whitespace-nowrap'>
                  <div className='text-sm'>{l.targetName || '-'}</div>
                  <div className='text-xs text-muted-foreground'>{[l.targetType, l.targetId && `#${l.targetId}`].filter(Boolean).join(' ')}</div>
                </TableCell>
                <TableCell className='max-w-[360px] truncate' title={l.summary}>{l.summary}</TableCell>
                <TableCell className='whitespace-nowrap'>
                  <div className='text-sm'>{SOURCE_LABELS[l.source] ?? l.source}</div>
                  <div className='font-mono text-xs text-muted-foreground'>{l.ip || '-'}</div>
                </TableCell>
                <TableCell><Badge variant={l.success ? 'default' : 'destructive'}>{l.success ? '成功' : '失败'}</Badge></TableCell>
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

      <AuditDetailDialog id={detailId} onClose={() => setDetailId(null)} />
    </PageShell>
  )
}
