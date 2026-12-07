import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Copy, Loader2, MoreHorizontal, Maximize2, Plus, Search } from 'lucide-react'
import { toast } from 'sonner'
import { copyText } from '@/lib/clipboard'
import { modelApi, providerApi, type ModelSceneUsage } from '@/api/client'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import type { Model, Provider } from '@/api/types'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { PageShell } from '@/components/page-shell'
import { TableScroll } from '@/components/table-scroll'
import { useWorkspaceId } from '@/hooks/use-workspace'
import { modelsKey, providersKey } from './keys'
import { DisableDialog } from './disable-dialog'
import { ModelDialog } from './model-dialog'
import { Scenes } from '@/features/scenes'
import { ProviderDialog } from './provider-dialog'
import { ExportDialog, ImportDialog } from './transfer-dialogs'

const TYPE_TEXT: Record<string, string> = {
  openai_compatible: 'OpenAI 兼容',
  anthropic: 'Anthropic',
}

type DisableTarget = {
  models: Model[]
  usage: ModelSceneUsage[]
  /** 供应商维度的操作；缺省为模型批量停用 */
  provider?: { item: Provider; action: '停用' | '删除' }
}

type Removing = { kind: 'provider'; item: Provider } | { kind: 'model'; item: Model } | null

export function Providers() {
  const qc = useQueryClient()
  const ws = useWorkspaceId()
  const providers = useQuery({ queryKey: providersKey(ws), queryFn: providerApi.list, enabled: ws != null })
  const models = useQuery({ queryKey: modelsKey(ws), queryFn: () => modelApi.list(), enabled: ws != null })
  const [sceneModel, setSceneModel] = useState<Model | null>(null)
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [providerTarget, setProviderTarget] = useState<Provider | 'new' | null>(null)
  const [modelTarget, setModelTarget] = useState<Model | 'new' | null>(null)
  const [removing, setRemoving] = useState<Removing>(null)
  const [transfer, setTransfer] = useState<'export' | 'import' | null>(null)
  const [keyword, setKeyword] = useState('')
  const [usedOnly, setUsedOnly] = useState(false)
  const [testResults, setTestResults] = useState<Record<number, { ok: boolean; latencyMs?: number }>>({})

  const selected =
    providers.data?.find((p) => p.id === selectedId) ?? providers.data?.[0] ?? null
  // 启用的模型排在前面,其余保持原有顺序(sort 稳定)
  const selectedModels = (models.data?.filter((m) => m.providerId === selected?.id) ?? []).sort(
    (a, b) => Number(b.status === 'active') - Number(a.status === 'active'),
  )

  // 关联场景数：仅查询当前供应商下已启用的模型（后端按生效版本统计，含降级引用）
  const activeIds = selectedModels.filter((m) => m.status === 'active').map((m) => m.id)
  const sceneUsage = useQuery({
    queryKey: ['model-scene-usage', ws, activeIds],
    queryFn: () => modelApi.sceneUsage(activeIds),
    enabled: ws != null && activeIds.length > 0,
  })
  const sceneCount = (m: Model) =>
    m.status !== 'active' || !sceneUsage.data ? undefined : sceneUsage.data.filter((u) => u.modelId === m.id).length

  // 搜索（名称 / 上游标识 / 能力）
  const kw = keyword.trim().toLowerCase()
  const filteredModels = selectedModels.filter(
    (m) =>
      (!usedOnly || (sceneCount(m) ?? 0) > 0) &&
      (!kw || `${m.name} ${m.modelId} ${m.capabilities.join(' ')}`.toLowerCase().includes(kw)),
  )
  const filtering = kw !== '' || usedOnly

  const activeProviders = providers.data?.filter((p) => p.status === 'active') ?? []
  const disabledProviders = providers.data?.filter((p) => p.status !== 'active') ?? []

  const refresh = (withModels = true) => {
    qc.invalidateQueries({ queryKey: providersKey(ws) })
    if (withModels) qc.invalidateQueries({ queryKey: modelsKey(ws) })
  }
  const [disableTarget, setDisableTarget] = useState<DisableTarget | null>(null)
  const toggleProvider = useMutation({
    mutationFn: (p: Provider) => providerApi.setStatus(p.id, p.status === 'active' ? 'disabled' : 'active'),
    onSuccess: () => { toast.success('状态已更新'); setDisableTarget(null); refresh() },
    onError: () => setDisableTarget(null),
  })
  const setModelsStatus = useMutation({
    mutationFn: ({ models, status }: { models: Model[]; status: 'active' | 'disabled' }) =>
      modelApi.setStatusBatch(models.map((m) => m.id), status),
    onSuccess: (_r, { models, status }) => {
      toast.success(`已${status === 'active' ? '启用' : '停用'} ${models.length} 个模型`)
      setDisableTarget(null)
      refresh()
    },
    onError: () => setDisableTarget(null),
  })
  // 停用前检查这些模型是否被场景「当前生效版本」使用，有则弹窗提示具体场景
  const checkUsage = useMutation({
    mutationFn: (models: Model[]) => modelApi.sceneUsage(models.map((m) => m.id)),
    onSuccess: (usage, models) => {
      if (usage.length > 0) setDisableTarget({ models, usage })
      else setModelsStatus.mutate({ models, status: 'disabled' })
    },
  })
  // 停用/删除供应商前，检查其下模型的场景占用；有占用弹窗提示，无占用直接执行
  const checkProviderUsage = useMutation({
    mutationFn: ({ p }: { p: Provider; action: '停用' | '删除' }) => {
      const ms = models.data?.filter((m) => m.providerId === p.id) ?? []
      return ms.length === 0 ? Promise.resolve([]) : modelApi.sceneUsage(ms.map((m) => m.id))
    },
    onSuccess: (usage, { p, action }) => {
      const ms = models.data?.filter((m) => m.providerId === p.id) ?? []
      if (usage.length > 0) setDisableTarget({ models: ms, usage, provider: { item: p, action } })
      else if (action === '停用') toggleProvider.mutate(p)
      else setRemoving({ kind: 'provider', item: p })
    },
  })
  const changeStatus = (models: Model[], status: 'active' | 'disabled') => {
    if (models.length === 0) return
    if (status === 'active') setModelsStatus.mutate({ models, status })
    else checkUsage.mutate(models)
  }
  // 没有数据时保持开启，不随空列表联动
  const allActive = filteredModels.every((m) => m.status === 'active')
  const statusBusy =setModelsStatus.isPending || checkUsage.isPending
  // 表头开关作用于当前筛选后的模型：全部启用则为开，点击即全部停用，否则全部启用
  const syncModels = useMutation({
    mutationFn: (p: Provider) => providerApi.syncModels(p.id),
    onSuccess: (r) => {
      toast.success(r.added > 0 ? `已加载 ${r.added} 个新模型（已存在 ${r.existing} 个）` : `没有新模型（已存在 ${r.existing} 个）`)
      refresh()
    },
  })
  const testModel = useMutation({
    mutationFn: (m: Model) => modelApi.test(m.id),
    onSuccess: (r, m) => {
      setTestResults((prev) => ({ ...prev, [m.id]: { ok: r.ok, latencyMs: r.latencyMs } }))
      if (r.ok) toast.success(`「${m.name}」连通正常，耗时 ${r.latencyMs} ms`)
      else toast.error(`「${m.name}」测试失败：${r.message ?? '未知错误'}`)
    },
    onError: (_e, m) => setTestResults((prev) => ({ ...prev, [m.id]: { ok: false } })),
  })
  const copyModelId = async (modelId: string) => {
    if (await copyText(modelId)) toast.success('已复制模型标识')
    else toast.error('复制失败，请手动复制')
  }
  const remove = useMutation({
    mutationFn: (r: NonNullable<Removing>) =>
      r.kind === 'provider' ? providerApi.remove(r.item.id) : modelApi.remove(r.item.id),
    onSuccess: () => { toast.success('已删除'); setRemoving(null); refresh() },
    // 409（模型被场景引用）由全局错误提示展示后关闭对话框
    onError: () => setRemoving(null),
  })

  const renderProvider = (p: Provider) => (
          <div
            key={p.id}
            className={cn(
              'flex items-center gap-1 rounded-md border border-transparent transition-colors hover:bg-accent',
              selected?.id === p.id && 'border-primary bg-accent'
            )}
          >
            <button
              type='button'
              onClick={() => { setSelectedId(p.id); setKeyword(''); refresh() }}
              className='min-w-0 flex-1 px-2.5 py-1.5 text-start'
            >
              <div className={cn('truncate text-sm font-medium', p.status !== 'active' && 'text-muted-foreground')}>{p.name}</div>
              <div className='mt-0.5 flex items-center gap-1.5 text-xs text-muted-foreground'>
                <span className='shrink-0'>{TYPE_TEXT[p.type] ?? p.type}</span>
                <span className='truncate'>· {p.baseUrl}</span>
              </div>
            </button>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant='ghost' size='icon' className='me-1 size-7 shrink-0' aria-label='供应商操作'>
                  <MoreHorizontal />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align='end'>
                <DropdownMenuItem onSelect={() => setProviderTarget(p)}>编辑</DropdownMenuItem>
                <DropdownMenuItem
                  onSelect={() => (p.status === 'active' ? checkProviderUsage.mutate({ p, action: '停用' }) : toggleProvider.mutate(p))}
                >
                  {p.status === 'active' ? '停用' : '启用'}
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem variant='destructive' onSelect={() => checkProviderUsage.mutate({ p, action: '删除' })}>
                  删除
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
  )

  return (
    <PageShell
      fixed
      title='供应商与模型'
      description='供应商与模型按工作空间隔离，仅当前工作空间可用；被场景版本引用的模型只能停用，不能删除。'
      actions={<Button onClick={() => setProviderTarget('new')}><Plus />新建供应商</Button>}
    >
      <div className='grid min-h-0 flex-1 items-start gap-4 overflow-y-auto lg:grid-cols-[360px_minmax(0,1fr)] lg:grid-rows-[minmax(0,1fr)] lg:items-stretch lg:overflow-visible'>
        <Card className='h-fit gap-2 self-start py-3 lg:h-full lg:min-h-0 lg:self-stretch'>
          <CardHeader className='flex items-center justify-between px-3'>
            <CardTitle className='text-sm'>供应商</CardTitle>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant='ghost' size='icon' className='size-7' aria-label='导入导出'>
                  <MoreHorizontal />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align='end'>
                <DropdownMenuItem disabled={!providers.data?.length} onSelect={() => setTransfer('export')}>导出</DropdownMenuItem>
                <DropdownMenuItem onSelect={() => setTransfer('import')}>导入</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </CardHeader>
          <CardContent className='space-y-2 px-2 lg:min-h-0 lg:flex-1 lg:overflow-y-auto'>
            {providers.data?.length === 0 && <p className='px-1 text-sm text-muted-foreground'>暂无供应商</p>}
            {[
              { label: '启用', list: activeProviders },
              { label: '禁用', list: disabledProviders },
            ].map((g) =>
              g.list.length > 0 && (
                <div key={g.label} className='space-y-1'>
                  <div className='px-1.5 pt-1 text-xs text-muted-foreground'>{g.label}（{g.list.length}）</div>
                  {g.list.map(renderProvider)}
                </div>
              )
            )}
          </CardContent>
        </Card>

        <Card className='min-w-0 lg:min-h-0'>
          <CardHeader className='flex items-start justify-between gap-2'>
            <div>
              <CardTitle className='text-base'>
                {selected ? `${selected.name} 的模型` : '模型'}
              </CardTitle>
              {selected && (
                <p className='mt-1 text-xs text-muted-foreground'>
                  凭证：{selected.credentialSet ? selected.credentialMasked : '未设置'}
                </p>
              )}
            </div>
            {selected && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button variant='ghost' size='icon' className='size-8 shrink-0' aria-label='更多'>
                    <MoreHorizontal />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align='end'>
                  <DropdownMenuItem
                    disabled={selected.status !== 'active' || syncModels.isPending}
                    onSelect={() => syncModels.mutate(selected)}
                  >
                    {syncModels.isPending ? '加载中…' : '加载远端模型'}
                  </DropdownMenuItem>
                  <DropdownMenuItem onSelect={() => setModelTarget('new')}>注册模型</DropdownMenuItem>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem variant='destructive' onSelect={() => setRemoving({ kind: 'provider', item: selected })}>
                    删除
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            )}
          </CardHeader>
          <CardContent className='flex min-h-0 flex-1 flex-col'>
            {selected && selectedModels.length > 0 && (
              <div className='mb-3 flex shrink-0 flex-wrap items-center gap-2'>
                <div className='relative min-w-48 flex-1'>
                  <Search className='pointer-events-none absolute start-2.5 top-1/2 size-4 -translate-y-1/2 text-muted-foreground' />
                  <Input
                    className='ps-8'
                    placeholder='搜索模型名称 / 上游标识 / 能力…'
                    value={keyword}
                    onChange={(e) => setKeyword(e.target.value)}
                  />
                </div>
                <span className='text-xs text-muted-foreground'>
                  {filtering ? `${filteredModels.length} / ${selectedModels.length}` : `共 ${selectedModels.length}`} 个
                </span>
              </div>
            )}
            <TableScroll className='min-h-0 rounded-none border-0 [&_thead]:bg-card'>
            <Table className='min-w-[760px] table-fixed'>
              <TableHeader>
                <TableRow>
                  <TableHead>模型（名称 / 上游标识）</TableHead>
                  <TableHead className='w-24'>上下文</TableHead>
                  <TableHead className='w-32'>能力</TableHead>
                  <TableHead className='w-36'>单价（元/百万 token）</TableHead>
                  <TableHead className='w-32'>
                    <div className='flex items-center gap-2'>
                      关联场景
                      <Switch checked={usedOnly} onCheckedChange={setUsedOnly} aria-label='仅查看被使用的模型' title='仅查看被使用的模型' />
                    </div>
                  </TableHead>
                  <TableHead className='w-28'>
                    <div className='flex items-center justify-end gap-2'>
                      状态
                      <Switch
                        checked={allActive}
                        disabled={statusBusy}
                        onCheckedChange={(on) => filteredModels.length > 0 && changeStatus(filteredModels, on ? 'active' : 'disabled')}
                        aria-label={allActive ? '批量停用模型' : '批量启用模型'}
                      />
                    </div>
                  </TableHead>
                  <TableHead className='w-52 text-end'>操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {!selected && (
                  <TableRow><TableCell colSpan={7} className='h-20 text-center text-muted-foreground'>请先新建并选择供应商</TableCell></TableRow>
                )}
                {selected && selectedModels.length === 0 && (
                  <TableRow><TableCell colSpan={7} className='h-20 text-center text-muted-foreground'>该供应商下暂无模型</TableCell></TableRow>
                )}
                {selectedModels.length > 0 && filteredModels.length === 0 && (
                  <TableRow><TableCell colSpan={7} className='h-20 text-center text-muted-foreground'>没有匹配的模型</TableCell></TableRow>
                )}
                {filteredModels.map((m) => (
                  <TableRow key={m.id}>
                    <TableCell>
                      <div className='font-medium'>{m.name}</div>
                      <div className='mt-0.5 flex items-center gap-1 font-mono text-xs text-muted-foreground'>
                        <span className='break-all'>{m.modelId}</span>
                        <Button
                          variant='ghost'
                          size='icon'
                          className='size-6 shrink-0'
                          aria-label='复制模型标识'
                          onClick={() => copyModelId(m.modelId)}
                        >
                          <Copy className='size-3' />
                        </Button>
                      </div>
                    </TableCell>
                    <TableCell>{m.contextLength ? m.contextLength.toLocaleString() : '-'}</TableCell>
                    <TableCell className='space-x-1'>
                      {m.capabilities.map((c) => <Badge key={c} variant='secondary'>{c}</Badge>)}
                    </TableCell>
                    <TableCell className='text-xs tabular-nums'>
                      {m.pricing.input === 0 && m.pricing.output === 0 ? (
                        <span className='text-muted-foreground'>未定价</span>
                      ) : (
                        <div title={`单位：元 / 百万 token；缓存命中 ${m.pricing.cacheHit ?? '同输入价'} / 缓存创建 ${m.pricing.cacheWrite ?? '同输入价'}`}>
                          入 ¥{m.pricing.input} / 出 ¥{m.pricing.output}
                        </div>
                      )}
                    </TableCell>
                    <TableCell>
                      {(() => {
                        const n = sceneCount(m)
                        return n == null ? '-' : n === 0 ? <span className='text-muted-foreground/50'>0</span> : (
                          <Button variant='link' className='h-auto gap-1 p-0' aria-label={`查看 ${n} 个关联场景`} onClick={() => setSceneModel(m)}>
                            {n}<Maximize2 className='size-3.5' />
                          </Button>
                        )
                      })()}
                    </TableCell>
                    <TableCell>
                      <div className='flex justify-end'>
                      <Switch
                        checked={m.status === 'active'}
                        disabled={statusBusy}
                        onCheckedChange={(on) => changeStatus([m], on ? 'active' : 'disabled')}
                        aria-label={m.status === 'active' ? '停用模型' : '启用模型'}
                      />
                      </div>
                    </TableCell>
                    <TableCell className='w-52'>
                     <div className='flex items-center justify-end gap-1'>
                      <span
                        className={cn(
                          'w-24 truncate text-end text-xs',
                          testResults[m.id]?.ok ? 'text-green-600' : 'text-destructive'
                        )}
                      >
                        {testResults[m.id] &&
                          (testResults[m.id].ok
                            ? `成功 · ${testResults[m.id].latencyMs}ms`
                            : '失败')}
                      </span>
                      <Button
                        variant='ghost'
                        size='sm'
                        className='w-16 shrink-0'
                        disabled={testModel.isPending && testModel.variables?.id === m.id}
                        onClick={() => testModel.mutate(m)}
                      >
                        {testModel.isPending && testModel.variables?.id === m.id && <Loader2 className='animate-spin' />}
                        测试
                      </Button>
                      <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                          <Button variant='ghost' size='icon' className='size-8' aria-label='更多操作'>
                            <MoreHorizontal />
                          </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align='end'>
                          <DropdownMenuItem onSelect={() => setModelTarget(m)}>编辑</DropdownMenuItem>
                          <DropdownMenuItem variant='destructive' onSelect={() => setRemoving({ kind: 'model', item: m })}>
                            删除
                          </DropdownMenuItem>
                        </DropdownMenuContent>
                      </DropdownMenu>
                     </div>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            </TableScroll>
          </CardContent>
        </Card>
      </div>

      <Dialog open={!!sceneModel} onOpenChange={(o) => !o && setSceneModel(null)}>
        <DialogContent className='max-h-[90vh] overflow-y-auto sm:max-w-5xl'>
          <DialogHeader><DialogTitle>关联场景：{sceneModel?.name}</DialogTitle></DialogHeader>
          {sceneModel && <Scenes embeddedModelId={sceneModel.id} />}
        </DialogContent>
      </Dialog>
      {transfer === 'export' && <ExportDialog providers={providers.data ?? []} onClose={() => setTransfer(null)} />}
      {transfer === 'import' && <ImportDialog onClose={() => setTransfer(null)} onImported={() => refresh()} />}
      <ProviderDialog target={providerTarget} onClose={() => setProviderTarget(null)} onSaved={(p, changed) => { setSelectedId(p.id); refresh(changed) }} />
      <ModelDialog key={modelTarget === 'new' ? 'new' : modelTarget?.id ?? 'closed'} target={modelTarget} providerId={selected?.id} onClose={() => setModelTarget(null)} onSaved={() => refresh()} />
      {disableTarget && (
        <DisableDialog
          models={disableTarget.models}
          usage={disableTarget.usage}
          onUsageChange={(usage) => setDisableTarget({ ...disableTarget, usage })}
          onClose={() => setDisableTarget(null)}
          subject={disableTarget.provider ? '供应商' : '模型'}
          action={disableTarget.provider?.action ?? '停用'}
          onConfirm={() => {
            const pv = disableTarget.provider
            if (!pv) setModelsStatus.mutate({ models: disableTarget.models, status: 'disabled' })
            else if (pv.action === '停用') toggleProvider.mutate(pv.item)
            else { setDisableTarget(null); setRemoving({ kind: 'provider', item: pv.item }) }
          }}
          confirming={setModelsStatus.isPending || toggleProvider.isPending}
        />
      )}
      <ConfirmDialog
        open={!!removing}
        onOpenChange={(o) => !o && setRemoving(null)}
        title={removing?.kind === 'provider' ? '删除供应商' : '删除模型'}
        desc={`确定删除「${removing?.item.name}」吗？将同时删除其下所有模型；若模型已被场景引用，将无法删除，请改为停用。`}
        confirmText='删除'
        cancelBtnText='取消'
        destructive
        isLoading={remove.isPending}
        handleConfirm={() => removing && remove.mutate(removing)}
      />
    </PageShell>
  )
}
