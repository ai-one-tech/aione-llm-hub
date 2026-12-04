import { useEffect, useState, type ReactNode } from 'react'
import { z } from 'zod'
import { Controller, useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { ChevronDown, Copy, Download, FileSpreadsheet, FileJson, FlaskConical, MoreHorizontal, ScrollText, Pencil, Plus, RotateCcw, Search as SearchIcon, Trash2, Upload, X } from 'lucide-react'
import { toast } from 'sonner'
import { modelApi, providerApi, sceneApi } from '@/api/client'
import { SceneTypeBadge } from './scene-type-badge'
import { SCENE_TASK_LABEL, type Scene, type SceneTaskType } from '@/api/types'
import { useWorkspaceId } from '@/hooks/use-workspace'
import { fmtTime } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Field } from '@/components/form-field'
import { PageShell } from '@/components/page-shell'
import { SearchSelect } from '@/components/search-select'
import { TableScroll } from '@/components/table-scroll'
import { WorkspaceGate } from '@/components/workspace-gate'
import { ExcelImportDialog } from './excel-import-dialog'
import { exportScenes, exportScenesExcel } from './export'
import { ImportDialog } from './transfer-dialogs'
import { sceneUsesModel } from './model-usage'

const PAGE_SIZE_OPTIONS = [10, 20, 50, 100]
const ALL = 'all'

type Filters = { keyword: string; taskType: string; active: string; createdBy: string; providerId: string; modelId: string }
const EMPTY_FILTERS: Filters = { keyword: '', taskType: ALL, active: ALL, createdBy: '', providerId: ALL, modelId: ALL }

// 列表的查询条件与分页：进入详情/调试台等子页面再返回时保留（会话内有效，按工作空间区分）
type ListState = { draft: Filters; filters: Filters; page: number; pageSize: number }
const listStateKey = (ws: number | null) => `scenes:list-state:${ws ?? 0}`
function loadListState(ws: number | null): ListState {
  const empty: ListState = { draft: EMPTY_FILTERS, filters: EMPTY_FILTERS, page: 1, pageSize: PAGE_SIZE_OPTIONS[0] }
  try {
    const p = JSON.parse(sessionStorage.getItem(listStateKey(ws)) ?? 'null') as Partial<ListState> | null
    if (!p) return empty
    return {
      draft: { ...EMPTY_FILTERS, ...p.draft },
      filters: { ...EMPTY_FILTERS, ...p.filters },
      page: Number.isInteger(p.page) && p.page! > 0 ? p.page! : 1,
      pageSize: PAGE_SIZE_OPTIONS.includes(p.pageSize as number) ? p.pageSize! : empty.pageSize,
    }
  } catch {
    return empty
  }
}

// 关键字同时匹配编码、名称、描述；其余条件为精确 / 包含匹配。
// 供应商 / 模型筛选只看当前生效版本（主模型或降级模型）。
function matchScene(s: Scene, f: Filters, providerOf: (modelId: number) => number | undefined) {
  const kw = f.keyword.trim().toLowerCase()
  if (kw && ![s.sceneCode, s.name, s.description].some((v) => v?.toLowerCase().includes(kw))) return false
  if (f.taskType !== ALL && s.taskType !== f.taskType) return false
  if (f.active === 'active' && !s.activeVersionId) return false
  if (f.active === 'inactive' && s.activeVersionId) return false
  if (f.modelId !== ALL && !sceneUsesModel(s, Number(f.modelId))) return false
  if (f.providerId !== ALL) {
    const ids = [s.activeModelId, s.activeFallbackModelId].filter((x): x is number => x != null)
    if (!ids.some((id) => providerOf(id) === Number(f.providerId))) return false
  }
  const cb = f.createdBy.trim().toLowerCase()
  return !cb || s.createdBy?.toLowerCase().includes(cb)
}

const schema = z.object({
  sceneCode: z.string().refine((v) => v === '' || /^[A-Za-z0-9][A-Za-z0-9_.-]{1,62}$/.test(v), '2~63 位字母、数字、下划线、点或连字符，且以字母或数字开头'),
  name: z.string().trim().min(1, '请输入名称'),
  description: z.string(),
  taskType: z.enum(['chat', 'embedding']),
})
type Values = z.infer<typeof schema>

function SceneDialog({ target, onClose, onSaved }: { target: Scene | 'new' | null; onClose: () => void; onSaved: () => void }) {
  const editing = target && target !== 'new' ? target : null
  const { register, handleSubmit, control, formState: { errors } } = useForm<Values>({
    resolver: zodResolver(schema),
    values: { sceneCode: editing?.sceneCode ?? '', name: editing?.name ?? '', description: editing?.description ?? '', taskType: editing?.taskType ?? 'chat' },
  })
  const save = useMutation({
    mutationFn: (v: Values) =>
      editing ? sceneApi.update(editing.id, v) : sceneApi.create(v),
    onSuccess: () => { toast.success('已保存'); onSaved(); onClose() },
  })
  return (
    <Dialog open={!!target} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader><DialogTitle>{editing ? '编辑场景' : '新建场景'}</DialogTitle></DialogHeader>
        <form id='scene-form' onSubmit={handleSubmit((v) => save.mutate(v))} className='space-y-4'>
          <Field label='类型' hint={editing ? '场景类型创建后不可修改' : '创建后不可修改'}>
            <Controller
              control={control}
              name='taskType'
              render={({ field }) => (
                <RadioGroup value={field.value} onValueChange={field.onChange} disabled={!!editing} className='grid-cols-2 gap-3'>
                  {(Object.keys(SCENE_TASK_LABEL) as SceneTaskType[]).map((t) => (
                    <Label key={t} htmlFor={`scene-type-${t}`} className={`flex items-start gap-3 rounded-md border p-3 ${editing ? 'opacity-60' : ''}`}>
                      <RadioGroupItem id={`scene-type-${t}`} value={t} className='mt-0.5' />
                      <span className='grid gap-1'>
                        <span>{SCENE_TASK_LABEL[t]}</span>
                        <span className='text-xs font-normal text-muted-foreground'>
                          {t === 'chat' ? '提示词模板 + 变量 + 调用参数' : '仅配置模型，请求体原样透传到 /v1/embeddings'}
                        </span>
                      </span>
                    </Label>
                  ))}
                </RadioGroup>
              )}
            />
          </Field>
          <Field label='名称' required error={errors.name?.message}><Input {...register('name')} /></Field>
          <Field label='场景编码' error={errors.sceneCode?.message} hint={editing ? '修改后，调用方、API Key 白名单中引用旧编码的需同步更新' : '选填，业务调用时使用，如 summary.news；留空则自动生成 10 位小写字母'}>
            <Input {...register('sceneCode')} />
          </Field>
          <Field label='描述'><Textarea rows={3} {...register('description')} /></Field>
        </form>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button type='submit' form='scene-form' disabled={save.isPending}>保存</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

// embeddedModelId：在弹窗中复用，预置模型筛选，不含页面外壳与会话态记忆。
export function Scenes({ embeddedModelId }: { embeddedModelId?: number } = {}) {
  const embedded = embeddedModelId != null
  const qc = useQueryClient()
  const ws = useWorkspaceId()
  const key = ['scenes', ws]
  const { data, isLoading } = useQuery({ queryKey: key, queryFn: sceneApi.list, enabled: ws != null })
  const models = useQuery({ queryKey: ['models', ws], queryFn: () => modelApi.list(), enabled: ws != null })
  const providers = useQuery({ queryKey: ['providers', ws], queryFn: providerApi.list, enabled: ws != null })
  const modelName = (id: number) => {
    const m = models.data?.find((x) => x.id === id)
    if (!m) return `#${id}`
    const p = providers.data?.find((x) => x.id === m.providerId)
    return p ? `${p.name} / ${m.name}` : m.name
  }
  const [target, setTarget] = useState<Scene | 'new' | null>(null)
  const copy = useMutation({
    mutationFn: (id: number) => sceneApi.copy(id),
    onSuccess: (s) => { toast.success(`已复制为「${s.sceneCode}」`); qc.invalidateQueries({ queryKey: key }) },
  })
  const [selected, setSelected] = useState<number[]>([])
  const [importing, setImporting] = useState<'json' | 'excel' | null>(null)
  const exporting = useMutation({ mutationFn: (ids: number[]) => exportScenes(ids, () => setSelected([])) })
  const exportingXlsx = useMutation({
    mutationFn: (ids: number[]) => {
      const noActive = data?.filter((s) => ids.includes(s.id) && !s.activeVersionId).length ?? 0
      if (noActive > 0) toast.info(`${noActive} 个场景没有生效版本，Excel 中将跳过`)
      return exportScenesExcel(ids, () => setSelected([]))
    },
  })
  const [init] = useState<ListState>(() => {
    if (!embedded) return loadListState(ws)
    const m = models.data?.find((x) => x.id === embeddedModelId)
    const f = { ...EMPTY_FILTERS, modelId: String(embeddedModelId), providerId: m ? String(m.providerId) : ALL }
    return { draft: f, filters: f, page: 1, pageSize: PAGE_SIZE_OPTIONS[0] }
  })
  const [draft, setDraft] = useState<Filters>(init.draft)
  const [filters, setFilters] = useState<Filters>(init.filters)
  const setD = (p: Partial<Filters>) => setDraft((d) => ({ ...d, ...p }))
  const applyFilters = (f: Filters) => { setFilters(f); setPage(1) }
  const [page, setPage] = useState(init.page)
  const [pageSize, setPageSize] = useState(init.pageSize)
  useEffect(() => {
    if (embedded) return
    try { sessionStorage.setItem(listStateKey(ws), JSON.stringify({ draft, filters, page, pageSize })) } catch { /* 忽略：仅失去记忆功能 */ }
  }, [ws, embedded, draft, filters, page, pageSize])
  const list = data?.filter((s) => matchScene(s, filters, (id) => models.data?.find((x) => x.id === id)?.providerId))
  const total = list?.length ?? 0
  const totalPages = Math.max(1, Math.ceil(total / pageSize))
  const curPage = Math.min(page, totalPages)
  const rows = list?.slice((curPage - 1) * pageSize, curPage * pageSize) ?? []
  const pageIds = rows.map((s) => s.id)
  const allIds = data?.map((s) => s.id) ?? []
  const picked = selected.filter((id) => allIds.includes(id)) // 跨页保留勾选
  const pagePicked = pageIds.filter((id) => selected.includes(id))
  const allChecked = pageIds.length > 0 && pagePicked.length === pageIds.length
  const [removing, setRemoving] = useState<Scene | null>(null)
  const remove = useMutation({
    mutationFn: (id: number) => sceneApi.remove(id),
    onSuccess: () => { toast.success('已删除'); setRemoving(null); qc.invalidateQueries({ queryKey: key }) },
  })

  const wrap = (children: ReactNode) => embedded ? <>{children}</> : (
    <PageShell fixed
      title='场景'
      description='业务只认 sceneCode；提示词（推理）、模型与参数以不可变版本管理，可随时激活任一历史版本，每次切换都会留下记录。'
      actions={
        <div className='flex gap-2'>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant='outline' disabled={ws == null}><Upload />导入<ChevronDown /></Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align='end'>
              <DropdownMenuItem onClick={() => setImporting('json')}><FileJson />导入 JSON</DropdownMenuItem>
              <DropdownMenuItem onClick={() => setImporting('excel')}><FileSpreadsheet />导入 Excel</DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
          <Button disabled={ws == null} onClick={() => setTarget('new')}><Plus />新建场景</Button>
        </div>
      }
    >
      {children}
    </PageShell>
  )

  return wrap(
      <WorkspaceGate>
        <div className='mb-4 grid gap-3 rounded-md border p-4 sm:grid-cols-2 lg:grid-cols-4'>
          <Field label='关键字'>
            <Input
              placeholder='编码 / 名称 / 描述'
              value={draft.keyword}
              onChange={(e) => setD({ keyword: e.target.value })}
              onKeyDown={(e) => e.key === 'Enter' && applyFilters(draft)}
            />
          </Field>
          <Field label='类型'>
            <Select value={draft.taskType} onValueChange={(v) => setD({ taskType: v })}>
              <SelectTrigger className='w-full'><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={ALL}>全部</SelectItem>
                {(Object.keys(SCENE_TASK_LABEL) as SceneTaskType[]).map((t) => <SelectItem key={t} value={t}>{SCENE_TASK_LABEL[t]}</SelectItem>)}
              </SelectContent>
            </Select>
          </Field>
          <Field label='生效状态'>
            <Select value={draft.active} onValueChange={(v) => setD({ active: v })}>
              <SelectTrigger className='w-full'><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={ALL}>全部</SelectItem>
                <SelectItem value='active'>已生效</SelectItem>
                <SelectItem value='inactive'>未生效</SelectItem>
              </SelectContent>
            </Select>
          </Field>
          <Field label='供应商'>
            <SearchSelect
              value={draft.providerId === ALL ? '' : draft.providerId}
              onChange={(v) => setD({ providerId: v || ALL, modelId: ALL })}
              allLabel='全部'
              placeholder='搜索供应商…'
              options={(providers.data ?? []).map((p) => ({ value: String(p.id), label: p.name }))}
            />
          </Field>
          <Field label='模型'>
            <SearchSelect
              value={draft.modelId === ALL ? '' : draft.modelId}
              onChange={(v) => setD({ modelId: v || ALL })}
              allLabel='全部'
              placeholder='搜索模型…'
              options={(models.data ?? [])
                .filter((m) => draft.providerId === ALL || String(m.providerId) === draft.providerId)
                .map((m) => ({ value: String(m.id), label: m.name }))}
            />
          </Field>
          <Field label='创建人'>
            <Input value={draft.createdBy} onChange={(e) => setD({ createdBy: e.target.value })} onKeyDown={(e) => e.key === 'Enter' && applyFilters(draft)} />
          </Field>
          <div className='flex items-end gap-2 sm:col-span-2 lg:col-span-4'>
            <Button onClick={() => applyFilters(draft)}><SearchIcon />查询</Button>
            <Button variant='outline' onClick={() => { setDraft(EMPTY_FILTERS); applyFilters(EMPTY_FILTERS) }}><RotateCcw />重置</Button>
          </div>
        </div>

        <TableScroll>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className='w-10'>
                  <Checkbox
                    className='rounded-sm'
                    aria-label='全选'
                    checked={allChecked ? true : pagePicked.length > 0 ? 'indeterminate' : false}
                    onCheckedChange={(v) => setSelected((c) => (v ? [...new Set([...c, ...pageIds])] : c.filter((i) => !pageIds.includes(i))))}
                  />
                </TableHead>
                <TableHead>名称</TableHead>
                <TableHead>类型</TableHead>
                <TableHead>生效版本</TableHead>
                <TableHead>模型 / 降级</TableHead>
                <TableHead>最近切换</TableHead>
                <TableHead className='text-end'>操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {isLoading && <TableRow><TableCell colSpan={8} className='h-24 text-center text-muted-foreground'>加载中…</TableCell></TableRow>}
              {!isLoading && total === 0 && <TableRow><TableCell colSpan={8} className='h-24 text-center text-muted-foreground'>{data?.length ? '没有符合条件的场景' : '暂无场景'}</TableCell></TableRow>}
              {rows.map((s) => (
                <TableRow key={s.id} data-state={selected.includes(s.id) ? 'selected' : undefined}>
                  <TableCell>
                    <Checkbox
                      className='rounded-sm'
                      aria-label={`选择 ${s.sceneCode}`}
                      checked={selected.includes(s.id)}
                      onCheckedChange={(v) => setSelected((c) => (v ? [...c, s.id] : c.filter((i) => i !== s.id)))}
                    />
                  </TableCell>
                  <TableCell>
                    <div className='font-medium'>{s.name}</div>
                    <div className='font-mono text-xs text-muted-foreground'>{s.sceneCode}</div>
                  </TableCell>
                  <TableCell><SceneTypeBadge type={s.taskType} /></TableCell>
                  <TableCell>
                    {s.activeVersionId ? <Badge>v{s.activeVersionNo ?? '?'}</Badge> : <Badge variant='outline'>未生效</Badge>}
                  </TableCell>
                  <TableCell>
                    {s.activeModelId ? (
                      <>
                        <div>{modelName(s.activeModelId)}</div>
                        {s.activeFallbackModelId && <div className='text-xs text-muted-foreground'>降级：{modelName(s.activeFallbackModelId)}</div>}
                      </>
                    ) : '-'}
                  </TableCell>
                  <TableCell>{s.activatedAt ? `${s.activatedBy} · ${fmtTime(s.activatedAt)}` : '-'}</TableCell>
                  <TableCell className='space-x-1 text-end'>
                    <Button variant='ghost' size='sm' asChild>
                      <Link to='/scenes/$sceneId' params={{ sceneId: String(s.id) }}>版本管理</Link>
                    </Button>
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button variant='ghost' size='icon' className='size-8' aria-label='更多操作'><MoreHorizontal /></Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align='end'>
                        {s.taskType !== 'embedding' && (
                          <DropdownMenuItem asChild>
                            <Link to='/playground' search={{ scene: s.sceneCode }}><FlaskConical />测试</Link>
                          </DropdownMenuItem>
                        )}
                        <DropdownMenuItem asChild>
                          <Link to='/call-logs' search={{ sceneCode: s.sceneCode }}><ScrollText />查看请求日志</Link>
                        </DropdownMenuItem>
                        <DropdownMenuItem onClick={() => setTarget(s)}><Pencil />编辑</DropdownMenuItem>
                        <DropdownMenuItem disabled={copy.isPending} onClick={() => copy.mutate(s.id)}><Copy />复制</DropdownMenuItem>
                        <DropdownMenuItem className='text-destructive' onClick={() => setRemoving(s)}><Trash2 />删除</DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableScroll>
        <div className='mt-4 flex min-h-8 items-center justify-between gap-4 text-sm text-muted-foreground'>
          {picked.length > 0 ? (
            <div className='flex items-center gap-2'>
              <span className='text-foreground'>已选 {picked.length} 项</span>
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button size='sm' disabled={exporting.isPending || exportingXlsx.isPending}><Download />批量导出<ChevronDown /></Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align='start' side='top'>
                  <DropdownMenuItem onClick={() => exporting.mutate(picked)}><FileJson />导出 JSON（含全部版本）</DropdownMenuItem>
                  <DropdownMenuItem onClick={() => exportingXlsx.mutate(picked)}><FileSpreadsheet />导出 Excel（仅生效版本）</DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
              <Button size='icon' variant='ghost' className='size-7' aria-label='取消选择' onClick={() => setSelected([])}><X /></Button>
            </div>
          ) : (
            <span>共 {total} 条</span>
          )}
          <div className='flex items-center gap-2'>
            <span>每页</span>
            <Select value={String(pageSize)} onValueChange={(v) => { setPageSize(Number(v)); setPage(1) }}>
              <SelectTrigger size='sm' className='w-20'><SelectValue /></SelectTrigger>
              <SelectContent>
                {PAGE_SIZE_OPTIONS.map((n) => <SelectItem key={n} value={String(n)}>{n}</SelectItem>)}
              </SelectContent>
            </Select>
            <span>条</span>
            <Button size='sm' variant='outline' disabled={curPage <= 1} onClick={() => setPage(curPage - 1)}>上一页</Button>
            <span>{curPage} / {totalPages}</span>
            <Button size='sm' variant='outline' disabled={curPage >= totalPages} onClick={() => setPage(curPage + 1)}>下一页</Button>
          </div>
        </div>
        {importing === 'json' && <ImportDialog onClose={() => setImporting(null)} onImported={() => qc.invalidateQueries({ queryKey: key })} />}
        {importing === 'excel' && <ExcelImportDialog onClose={() => setImporting(null)} onImported={() => qc.invalidateQueries({ queryKey: key })} />}
        <SceneDialog target={target} onClose={() => setTarget(null)} onSaved={() => qc.invalidateQueries({ queryKey: key })} />
        <ConfirmDialog
          open={!!removing}
          onOpenChange={(o) => !o && setRemoving(null)}
          title='删除场景'
          desc={`确定删除「${removing?.sceneCode}」吗？删除后调用该 sceneCode 将返回 404。`}
          confirmText='删除'
          cancelBtnText='取消'
          destructive
          isLoading={remove.isPending}
          handleConfirm={() => removing && remove.mutate(removing.id)}
        />
      </WorkspaceGate>
  )
}
