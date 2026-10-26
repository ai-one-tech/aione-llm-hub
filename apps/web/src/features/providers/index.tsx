import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Copy, Loader2, MoreHorizontal, Plus, RefreshCw, Search } from 'lucide-react'
import { toast } from 'sonner'
import { copyText } from '@/lib/clipboard'
import { modelApi, providerApi } from '@/api/client'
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
import { StatusBadge } from '@/components/status-badge'
import { modelsKey, providersKey } from './keys'
import { ModelDialog } from './model-dialog'
import { ProviderDialog } from './provider-dialog'

const TYPE_TEXT: Record<string, string> = {
  openai_compatible: 'OpenAI 兼容',
  anthropic: 'Anthropic',
}

type Removing = { kind: 'provider'; item: Provider } | { kind: 'model'; item: Model } | null

export function Providers() {
  const qc = useQueryClient()
  const providers = useQuery({ queryKey: providersKey, queryFn: providerApi.list })
  const models = useQuery({ queryKey: modelsKey, queryFn: () => modelApi.list() })
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [providerTarget, setProviderTarget] = useState<Provider | 'new' | null>(null)
  const [modelTarget, setModelTarget] = useState<Model | 'new' | null>(null)
  const [removing, setRemoving] = useState<Removing>(null)
  const [keyword, setKeyword] = useState('')
  const [statusFilter, setStatusFilter] = useState<'all' | 'active' | 'disabled'>('all')
  const [testResults, setTestResults] = useState<Record<number, { ok: boolean; latencyMs?: number }>>({})

  const selected =
    providers.data?.find((p) => p.id === selectedId) ?? providers.data?.[0] ?? null
  // 启用的模型排在前面,其余保持原有顺序(sort 稳定)
  const selectedModels = (models.data?.filter((m) => m.providerId === selected?.id) ?? []).sort(
    (a, b) => Number(b.status === 'active') - Number(a.status === 'active'),
  )

  // 搜索（名称 / 上游标识 / 能力）+ 状态筛选；批量启停只作用于筛选后看到的模型
  const kw = keyword.trim().toLowerCase()
  const filteredModels = selectedModels.filter(
    (m) =>
      (statusFilter === 'all' || m.status === statusFilter) &&
      (!kw || `${m.name} ${m.modelId} ${m.capabilities.join(' ')}`.toLowerCase().includes(kw)),
  )
  const filtering = kw !== '' || statusFilter !== 'all'

  const refresh = (withModels = true) => {
    qc.invalidateQueries({ queryKey: providersKey })
    if (withModels) qc.invalidateQueries({ queryKey: modelsKey })
  }
  const toggleProvider = useMutation({
    mutationFn: (p: Provider) => providerApi.setStatus(p.id, p.status === 'active' ? 'disabled' : 'active'),
    onSuccess: () => { toast.success('状态已更新'); refresh() },
  })
  const toggleModel = useMutation({
    mutationFn: (m: Model) => modelApi.setStatus(m.id, m.status === 'active' ? 'disabled' : 'active'),
    onSuccess: () => { toast.success('状态已更新'); refresh() },
  })
  const allActive = filteredModels.length > 0 && filteredModels.every((m) => m.status === 'active')
  const someActive = filteredModels.some((m) => m.status === 'active')
  const toggleAll = useMutation({
    mutationFn: async (target: 'active' | 'disabled') => {
      const list = filteredModels.filter((m) => m.status !== target)
      await Promise.all(list.map((m) => modelApi.setStatus(m.id, target)))
      return { target, count: list.length }
    },
    onSuccess: (r) => {
      toast.success(`已${r.target === 'active' ? '启用' : '停用'} ${r.count} 个模型`)
      refresh()
    },
    onError: () => refresh(),
  })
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
    // 409（被引用/仍有模型）由全局错误提示展示后关闭对话框
    onError: () => setRemoving(null),
  })

  return (
    <PageShell
      title='供应商与模型'
      description='平台级配置，所有工作空间共用；被场景版本引用的模型只能停用，不能删除。'
      actions={<Button onClick={() => setProviderTarget('new')}><Plus />新建供应商</Button>}
    >
      <div className='grid items-start gap-4 lg:grid-cols-[300px_1fr]'>
        <Card className='h-fit gap-2 self-start py-3'>
          <CardHeader className='px-3'><CardTitle className='text-sm'>供应商</CardTitle></CardHeader>
          <CardContent className='space-y-1 px-2'>
            {providers.data?.length === 0 && <p className='px-1 text-sm text-muted-foreground'>暂无供应商</p>}
            {providers.data?.map((p) => (
              <button
                key={p.id}
                type='button'
                onClick={() => { setSelectedId(p.id); setKeyword(''); setStatusFilter('all') }}
                className={cn(
                  'w-full rounded-md border border-transparent px-2.5 py-1.5 text-start transition-colors hover:bg-accent',
                  selected?.id === p.id && 'border-primary bg-accent'
                )}
              >
                <div className='flex items-center justify-between gap-2'>
                  <span className='truncate text-sm font-medium'>{p.name}</span>
                  <StatusBadge status={p.status} />
                </div>
                <div className='mt-0.5 flex items-center gap-1.5 text-xs text-muted-foreground'>
                  <span className='shrink-0'>{TYPE_TEXT[p.type] ?? p.type}</span>
                  <span className='truncate'>· {p.baseUrl}</span>
                </div>
              </button>
            ))}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className='flex-row items-center justify-between'>
            <CardTitle className='text-base'>
              {selected ? `${selected.name} 的模型` : '模型'}
            </CardTitle>
            {selected && (
              <div className='flex flex-wrap items-center gap-1'>
                <span className='me-2 text-xs text-muted-foreground'>
                  凭证：{selected.credentialSet ? selected.credentialMasked : '未设置'}
                </span>
                <Button size='sm' variant='outline' onClick={() => setProviderTarget(selected)}>编辑</Button>
                <Button size='sm' variant='outline' onClick={() => toggleProvider.mutate(selected)}>
                  {selected.status === 'active' ? '停用' : '启用'}
                </Button>
                <Button size='sm' variant='outline' className='text-destructive' onClick={() => setRemoving({ kind: 'provider', item: selected })}>删除</Button>
                <Button
                  size='sm'
                  variant='outline'
                  disabled={selected.status !== 'active' || syncModels.isPending}
                  onClick={() => syncModels.mutate(selected)}
                >
                  <RefreshCw className={syncModels.isPending ? 'animate-spin' : ''} />
                  {syncModels.isPending ? '加载中…' : '加载远端模型'}
                </Button>
                <Button size='sm' onClick={() => setModelTarget('new')}><Plus />注册模型</Button>
              </div>
            )}
          </CardHeader>
          <CardContent>
            {selected && selectedModels.length > 0 && (
              <div className='mb-3 flex flex-wrap items-center gap-2'>
                <div className='relative min-w-48 flex-1'>
                  <Search className='pointer-events-none absolute start-2.5 top-1/2 size-4 -translate-y-1/2 text-muted-foreground' />
                  <Input
                    className='ps-8'
                    placeholder='搜索模型名称 / 上游标识 / 能力…'
                    value={keyword}
                    onChange={(e) => setKeyword(e.target.value)}
                  />
                </div>
                <div className='flex items-center gap-1'>
                  {([['all', '全部'], ['active', '启用'], ['disabled', '停用']] as const).map(([v, label]) => (
                    <Button key={v} size='sm' variant={statusFilter === v ? 'secondary' : 'ghost'} onClick={() => setStatusFilter(v)}>
                      {label}
                    </Button>
                  ))}
                </div>
                <span className='text-xs text-muted-foreground'>
                  {filtering ? `${filteredModels.length} / ${selectedModels.length}` : `共 ${selectedModels.length}`} 个
                </span>
              </div>
            )}
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>模型（名称 / 上游标识）</TableHead>
                  <TableHead>上下文</TableHead>
                  <TableHead>能力</TableHead>
                  <TableHead>
                    <div className='flex items-center justify-end gap-2'>
                      状态
                      <Switch
                        checked={allActive}
                        className={!allActive && someActive ? 'opacity-60' : undefined}
                        disabled={filteredModels.length === 0 || toggleAll.isPending}
                        onCheckedChange={(v) => toggleAll.mutate(v ? 'active' : 'disabled')}
                        aria-label={allActive ? '停用当前列表模型' : '启用当前列表模型'}
                        title={filtering ? (allActive ? '一键停用当前筛选结果' : '一键启用当前筛选结果') : allActive ? '一键停用全部' : '一键启用全部'}
                      />
                    </div>
                  </TableHead>
                  <TableHead className='w-60 text-end'>操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {!selected && (
                  <TableRow><TableCell colSpan={5} className='h-20 text-center text-muted-foreground'>请先新建并选择供应商</TableCell></TableRow>
                )}
                {selected && selectedModels.length === 0 && (
                  <TableRow><TableCell colSpan={5} className='h-20 text-center text-muted-foreground'>该供应商下暂无模型</TableCell></TableRow>
                )}
                {selectedModels.length > 0 && filteredModels.length === 0 && (
                  <TableRow><TableCell colSpan={5} className='h-20 text-center text-muted-foreground'>没有匹配的模型</TableCell></TableRow>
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
                    <TableCell>
                      <div className='flex justify-end'>
                      <Switch
                        checked={m.status === 'active'}
                        disabled={toggleModel.isPending && toggleModel.variables?.id === m.id}
                        onCheckedChange={() => toggleModel.mutate(m)}
                        aria-label={m.status === 'active' ? '停用模型' : '启用模型'}
                      />
                      </div>
                    </TableCell>
                    <TableCell className='w-60'>
                     <div className='flex items-center justify-end gap-1'>
                      <span
                        className={cn(
                          'w-28 truncate text-end text-xs',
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
                        className='w-20 shrink-0'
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
          </CardContent>
        </Card>
      </div>

      <ProviderDialog target={providerTarget} onClose={() => setProviderTarget(null)} onSaved={(p, changed) => { setSelectedId(p.id); refresh(changed) }} />
      <ModelDialog target={modelTarget} providerId={selected?.id} onClose={() => setModelTarget(null)} onSaved={() => refresh()} />
      <ConfirmDialog
        open={!!removing}
        onOpenChange={(o) => !o && setRemoving(null)}
        title={removing?.kind === 'provider' ? '删除供应商' : '删除模型'}
        desc={`确定删除「${removing?.item.name}」吗？若已被引用或下面仍有模型，将无法删除，请改为停用。`}
        confirmText='删除'
        cancelBtnText='取消'
        destructive
        isLoading={remove.isPending}
        handleConfirm={() => removing && remove.mutate(removing)}
      />
    </PageShell>
  )
}
