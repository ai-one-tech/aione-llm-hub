import { useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Download, FileUp, History, Plus, RotateCcw } from 'lucide-react'
import { toast } from 'sonner'
import { apiKeyApi, evalDatasetApi, modelApi } from '@/api/client'
import type { EvalImportError, EvalItem } from '@/api/types'
import { useWorkspaceId } from '@/hooks/use-workspace'
import { fmtTime } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Field } from '@/components/form-field'
import { SearchSelect } from '@/components/search-select'
import { PageShell } from '@/components/page-shell'
import { WorkspaceGate } from '@/components/workspace-gate'

const PAGE_SIZE = 20

const short = (v: unknown, n = 60) => {
  const s = typeof v === 'string' ? v : JSON.stringify(v)
  return s.length > n ? `${s.slice(0, n)}…` : s
}

// ---- 新增 / 编辑条目 ----
function ItemDialog({ datasetId, target, onClose, onSaved }: { datasetId: number; target: EvalItem | 'new' | null; onClose: () => void; onSaved: () => void }) {
  const editing = target && target !== 'new' ? target : null
  const [input, setInput] = useState('')
  const [expected, setExpected] = useState('')
  const [tags, setTags] = useState('')
  const [opened, setOpened] = useState<typeof target>(null)
  if (target !== opened) {
    setOpened(target)
    setInput(editing ? JSON.stringify(editing.input, null, 2) : '{\n  \n}')
    setExpected(editing?.expectedOutput == null ? '' : typeof editing.expectedOutput === 'string' ? editing.expectedOutput : JSON.stringify(editing.expectedOutput, null, 2))
    setTags(editing?.tags.join(',') ?? '')
  }
  const save = useMutation({
    mutationFn: async () => {
      let parsed: Record<string, unknown>
      try { parsed = JSON.parse(input) } catch { throw new Error('输入变量不是合法 JSON') }
      if (parsed === null || Array.isArray(parsed) || typeof parsed !== 'object') throw new Error('输入变量必须是 JSON 对象')
      let exp: unknown
      const t = expected.trim()
      if (t) { try { exp = JSON.parse(t) } catch { exp = t } }
      const body = { input: parsed, expectedOutput: exp, tags: tags.split(/[,，]/).map((s) => s.trim()).filter(Boolean) }
      if (editing) return evalDatasetApi.updateItem(datasetId, editing.id, body)
      const r = await evalDatasetApi.addItem(datasetId, body)
      if (r.skipped > 0) throw new Error('该输入与已有条目重复，已跳过')
      return r
    },
    onSuccess: () => { toast.success('已保存'); onSaved(); onClose() },
    onError: (e) => { if (e instanceof Error && !('response' in e)) toast.error(e.message) },
  })
  return (
    <Dialog open={!!target} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-xl'>
        <DialogHeader><DialogTitle>{editing ? '编辑条目' : '新增条目'}</DialogTitle></DialogHeader>
        <div className='space-y-4'>
          <Field label='输入变量（JSON 对象）' required hint='键为 Scene 的变量名，如 {"text": "..."}'>
            <Textarea rows={7} className='font-mono text-xs' value={input} onChange={(e) => setInput(e.target.value)} />
          </Field>
          <Field label='期望输出' hint='可选；合法 JSON 按 JSON 保存，否则按文本'>
            <Textarea rows={4} className='font-mono text-xs' value={expected} onChange={(e) => setExpected(e.target.value)} />
          </Field>
          <Field label='标签' hint='逗号分隔'><Input value={tags} onChange={(e) => setTags(e.target.value)} /></Field>
        </div>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button disabled={save.isPending} onClick={() => save.mutate()}>保存</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

// ---- 从调用日志创建 ----
const ALL = '__all__'
type LogFilters = { from: string; to: string; status: string; apiKeyId: string; modelId: string; traceId: string; bizId: string; limit: string }
const EMPTY_FILTERS: LogFilters = { from: '', to: '', status: 'success', apiKeyId: '', modelId: '', traceId: '', bizId: '', limit: '100' }

function FromLogsDialog({ datasetId, open, onClose, onSaved }: { datasetId: number; open: boolean; onClose: () => void; onSaved: () => void }) {
  const ws = useWorkspaceId()
  const models = useQuery({ queryKey: ['models'], queryFn: () => modelApi.list(), enabled: open })
  const apiKeys = useQuery({ queryKey: ['api-keys', ws], queryFn: apiKeyApi.list, enabled: open && ws != null })
  const [f, setF] = useState<LogFilters>(EMPTY_FILTERS)
  const [matched, setMatched] = useState<number | null>(null)
  const set = (patch: Partial<LogFilters>) => { setF((d) => ({ ...d, ...patch })); setMatched(null) }

  // datetime-local（本地时区）→ RFC3339；留空由后端按"最近 30 天"处理
  const iso = (v: string) => (v ? new Date(v).toISOString() : undefined)
  const body = () => ({
    from: iso(f.from), to: iso(f.to), status: f.status === ALL ? undefined : f.status,
    apiKeyId: f.apiKeyId ? Number(f.apiKeyId) : undefined,
    modelId: f.modelId ? Number(f.modelId) : undefined,
    traceId: f.traceId.trim() || undefined, bizId: f.bizId.trim() || undefined,
    limit: Number(f.limit) || undefined,
  })
  const preview = useMutation({
    mutationFn: () => evalDatasetApi.fromLogs(datasetId, { ...body(), dryRun: true }),
    onSuccess: (r) => setMatched(r.matched),
  })
  const create = useMutation({
    mutationFn: () => evalDatasetApi.fromLogs(datasetId, body()),
    onSuccess: (r) => {
      toast.success(`新增 ${r.added} 条，跳过重复 ${r.skipped} 条${r.truncated ? `（匹配 ${r.matched} 条，已按上限截断）` : ''}`)
      onSaved(); onClose()
    },
  })
  const limit = Number(f.limit)
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-2xl' key={ws}>
        <DialogHeader>
          <DialogTitle>从调用日志创建条目</DialogTitle>
          <DialogDescription>仅限当前工作空间内、该评测集所绑 Scene 的历史调用；复制其输入变量并记录来源日志。时间留空默认最近 30 天。</DialogDescription>
        </DialogHeader>
        <div className='grid gap-3 sm:grid-cols-2'>
          <Field label='开始时间'><Input type='datetime-local' value={f.from} onChange={(e) => set({ from: e.target.value })} /></Field>
          <Field label='结束时间'><Input type='datetime-local' value={f.to} onChange={(e) => set({ to: e.target.value })} /></Field>
          <Field label='状态'>
            <Select value={f.status} onValueChange={(v) => set({ status: v })}>
              <SelectTrigger className='w-full'><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={ALL}>全部</SelectItem>
                <SelectItem value='success'>成功</SelectItem>
                <SelectItem value='failed'>失败</SelectItem>
                <SelectItem value='interrupted'>中断</SelectItem>
              </SelectContent>
            </Select>
          </Field>
          <Field label='模型'>
            <SearchSelect
              value={f.modelId}
              onChange={(v) => set({ modelId: v })}
              allLabel='全部'
              placeholder='搜索模型'
              options={(models.data ?? []).map((m) => ({ value: String(m.id), label: m.name }))}
            />
          </Field>
          <Field label='API Key'>
            <SearchSelect
              value={f.apiKeyId}
              onChange={(v) => set({ apiKeyId: v })}
              allLabel='全部'
              placeholder='搜索 Key 备注'
              options={(apiKeys.data ?? []).map((k) => ({ value: String(k.id), label: k.name, hint: k.keyMasked }))}
            />
          </Field>
          <Field label='条数上限'><Input type='number' min={1} value={f.limit} onChange={(e) => set({ limit: e.target.value })} /></Field>
          <Field label='traceId'><Input value={f.traceId} onChange={(e) => set({ traceId: e.target.value })} /></Field>
          <Field label='bizId'><Input value={f.bizId} onChange={(e) => set({ bizId: e.target.value })} /></Field>
        </div>
        {matched != null && <p className='text-sm'>匹配 <b>{matched}</b> 条日志{limit > 0 && matched > limit ? `，将取最新的 ${limit} 条` : ''}。</p>}
        <DialogFooter>
          <Button variant='outline' onClick={() => { setF(EMPTY_FILTERS); setMatched(null) }}><RotateCcw />重置</Button>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button variant='secondary' disabled={preview.isPending} onClick={() => preview.mutate()}>预览数量</Button>
          <Button disabled={create.isPending || matched === 0} onClick={() => create.mutate()}>创建条目</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

// ---- Excel 导入 ----
function downloadErrors(errors: EvalImportError[]) {
  const csv = ['行号,字段,原因', ...errors.map((e) => `${e.row},${e.field ?? ''},"${e.reason.replace(/"/g, '""')}"`)].join('\n')
  const url = URL.createObjectURL(new Blob(['﻿' + csv], { type: 'text/csv;charset=utf-8' }))
  const a = document.createElement('a')
  a.href = url; a.download = '导入错误报告.csv'; a.click()
  URL.revokeObjectURL(url)
}

function ImportDialog({ datasetId, open, onClose, onSaved }: { datasetId: number; open: boolean; onClose: () => void; onSaved: () => void }) {
  const fileRef = useRef<HTMLInputElement>(null)
  const [errors, setErrors] = useState<EvalImportError[]>([])
  const imp = useMutation({
    mutationFn: (f: File) => evalDatasetApi.importExcel(datasetId, f),
    onSuccess: (r) => {
      if (r.errors.length > 0) { setErrors(r.errors); toast.error(`存在 ${r.errors.length} 个错误，未导入任何数据`); return }
      toast.success(`导入 ${r.added} 条，跳过重复 ${r.skipped} 条`)
      onSaved(); onClose()
    },
  })
  const tpl = async () => {
    const blob = await evalDatasetApi.template(datasetId)
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url; a.download = `评测集${datasetId}-导入模板.xlsx`; a.click()
    URL.revokeObjectURL(url)
  }
  return (
    <Dialog open={open} onOpenChange={(o) => { if (!o) { setErrors([]); onClose() } }}>
      <DialogContent className='sm:max-w-lg'>
        <DialogHeader>
          <DialogTitle>导入 Excel</DialogTitle>
          <DialogDescription>列 = Scene 变量 + 可选「期望输出」+ 可选「标签」。任一行校验失败则整体不导入。</DialogDescription>
        </DialogHeader>
        <div className='flex items-center gap-2'>
          <Button variant='outline' onClick={tpl}><Download />下载模板</Button>
          <input ref={fileRef} type='file' accept='.xlsx' className='hidden'
            onChange={(e) => { const f = e.target.files?.[0]; if (f) { setErrors([]); imp.mutate(f) } e.target.value = '' }} />
          <Button disabled={imp.isPending} onClick={() => fileRef.current?.click()}><FileUp />选择文件并导入</Button>
        </div>
        {errors.length > 0 && (
          <div className='space-y-2'>
            <div className='flex items-center justify-between text-sm'>
              <span className='text-destructive'>共 {errors.length} 个错误行</span>
              <Button size='sm' variant='outline' onClick={() => downloadErrors(errors)}>下载错误报告</Button>
            </div>
            <div className='max-h-48 overflow-auto rounded-md border text-sm'>
              {errors.slice(0, 50).map((e, i) => (
                <div key={i} className='border-b px-3 py-1.5 last:border-0'>第 {e.row} 行{e.field ? `「${e.field}」` : ''}：{e.reason}</div>
              ))}
            </div>
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}

export function EvalDatasetDetail({ datasetId }: { datasetId: number }) {
  const qc = useQueryClient()
  const ws = useWorkspaceId()
  const [page, setPage] = useState(1)
  const dsKey = ['eval-dataset', ws, datasetId]
  const itemsKey = ['eval-items', ws, datasetId, page]
  const ds = useQuery({ queryKey: dsKey, queryFn: () => evalDatasetApi.get(datasetId), enabled: ws != null })
  const items = useQuery({ queryKey: itemsKey, queryFn: () => evalDatasetApi.items(datasetId, page, PAGE_SIZE), enabled: ws != null })
  const [target, setTarget] = useState<EvalItem | 'new' | null>(null)
  const [removing, setRemoving] = useState<EvalItem | null>(null)
  const [logsOpen, setLogsOpen] = useState(false)
  const [importOpen, setImportOpen] = useState(false)
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ['eval-items', ws, datasetId] })
    qc.invalidateQueries({ queryKey: dsKey })
  }
  const remove = useMutation({
    mutationFn: (id: number) => evalDatasetApi.removeItem(datasetId, id),
    onSuccess: () => { toast.success('已删除'); setRemoving(null); refresh() },
  })
  const totalPages = Math.max(1, Math.ceil((items.data?.total ?? 0) / PAGE_SIZE))

  return (
    <PageShell
      backTo='/eval-datasets'
      title={ds.data?.name ?? '评测集'}
      description={ds.data && <>绑定 Scene：<span className='font-mono'>{ds.data.sceneCode}</span> · 共 {ds.data.itemCount} 条</>}
      actions={
        <>
          <Button variant='outline' onClick={() => setImportOpen(true)}><FileUp />导入 Excel</Button>
          <Button variant='outline' onClick={() => setLogsOpen(true)}><History />从调用日志创建</Button>
          <Button onClick={() => setTarget('new')}><Plus />新增条目</Button>
        </>
      }
    >
      <WorkspaceGate>
        <div className='rounded-md border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>输入变量</TableHead>
                <TableHead>期望输出</TableHead>
                <TableHead>标签</TableHead>
                <TableHead>来源</TableHead>
                <TableHead>创建时间</TableHead>
                <TableHead className='text-end'>操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.isLoading && <TableRow><TableCell colSpan={6} className='h-24 text-center text-muted-foreground'>加载中…</TableCell></TableRow>}
              {items.data?.items.length === 0 && <TableRow><TableCell colSpan={6} className='h-24 text-center text-muted-foreground'>暂无条目</TableCell></TableRow>}
              {items.data?.items.map((it) => (
                <TableRow key={it.id}>
                  <TableCell className='max-w-80 font-mono text-xs break-all'>{short(it.input, 120)}</TableCell>
                  <TableCell className='max-w-56 font-mono text-xs break-all'>{it.expectedOutput == null ? '-' : short(it.expectedOutput)}</TableCell>
                  <TableCell className='space-x-1'>{it.tags.map((t) => <Badge key={t} variant='outline'>{t}</Badge>)}</TableCell>
                  <TableCell className='text-sm'>{it.sourceLogId ? `日志 #${it.sourceLogId}` : '手动 / 导入'}</TableCell>
                  <TableCell>{fmtTime(it.createdAt)}</TableCell>
                  <TableCell className='space-x-1 text-end'>
                    <Button variant='ghost' size='sm' onClick={() => setTarget(it)}>编辑</Button>
                    <Button variant='ghost' size='sm' className='text-destructive' onClick={() => setRemoving(it)}>删除</Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
        <div className='mt-3 flex items-center justify-end gap-2 text-sm'>
          <span className='text-muted-foreground'>第 {page} / {totalPages} 页</span>
          <Button variant='outline' size='sm' disabled={page <= 1} onClick={() => setPage(page - 1)}>上一页</Button>
          <Button variant='outline' size='sm' disabled={page >= totalPages} onClick={() => setPage(page + 1)}>下一页</Button>
        </div>
        <ItemDialog datasetId={datasetId} target={target} onClose={() => setTarget(null)} onSaved={refresh} />
        <FromLogsDialog datasetId={datasetId} open={logsOpen} onClose={() => setLogsOpen(false)} onSaved={refresh} />
        <ImportDialog datasetId={datasetId} open={importOpen} onClose={() => setImportOpen(false)} onSaved={refresh} />
        <ConfirmDialog
          open={!!removing}
          onOpenChange={(o) => !o && setRemoving(null)}
          title='删除条目'
          desc='确定删除该条目吗？'
          confirmText='删除'
          cancelBtnText='取消'
          destructive
          isLoading={remove.isPending}
          handleConfirm={() => removing && remove.mutate(removing.id)}
        />
      </WorkspaceGate>
    </PageShell>
  )
}
