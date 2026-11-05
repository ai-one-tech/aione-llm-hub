import { useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Plus } from 'lucide-react'
import { toast } from 'sonner'
import { evalDatasetApi, sceneApi } from '@/api/client'
import { SceneTypeBadge } from '@/features/scenes/scene-type-badge'
import type { EvalDataset } from '@/api/types'
import { useWorkspaceId } from '@/hooks/use-workspace'
import { fmtTime } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Field } from '@/components/form-field'
import { PageShell } from '@/components/page-shell'
import { TableScroll } from '@/components/table-scroll'
import { TablePagination } from '@/components/table-pagination'
import { SearchSelect } from '@/components/search-select'
import { WorkspaceGate } from '@/components/workspace-gate'

const schema = z.object({
  name: z.string().trim().min(1, '请输入名称'),
  description: z.string(),
})
type Values = z.infer<typeof schema>

function DatasetDialog({ target, onClose, onSaved }: { target: EvalDataset | 'new' | null; onClose: () => void; onSaved: () => void }) {
  const editing = target && target !== 'new' ? target : null
  const ws = useWorkspaceId()
  const scenes = useQuery({ queryKey: ['scenes', ws], queryFn: sceneApi.list, enabled: ws != null && target === 'new' })
  const [sceneId, setSceneId] = useState('')
  const { register, handleSubmit, formState: { errors } } = useForm<Values>({
    resolver: zodResolver(schema),
    values: { name: editing?.name ?? '', description: editing?.description ?? '' },
  })
  const save = useMutation({
    mutationFn: (v: Values) =>
      editing
        ? evalDatasetApi.update(editing.id, v)
        : evalDatasetApi.create({ sceneId: Number(sceneId), ...v }),
    onSuccess: () => { toast.success('已保存'); onSaved(); onClose() },
  })
  const submit = (v: Values) => {
    if (!editing && !sceneId) { toast.error('请选择绑定的场景'); return }
    save.mutate(v)
  }
  return (
    <Dialog open={!!target} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader><DialogTitle>{editing ? '编辑评测集' : '新建评测集'}</DialogTitle></DialogHeader>
        <form id='dataset-form' onSubmit={handleSubmit(submit)} className='space-y-4'>
          <Field label='名称' required error={errors.name?.message}><Input {...register('name')} /></Field>
          <Field label='绑定场景' required hint={editing ? '创建后不可修改' : '评测集的输入变量按该场景的变量定义校验'}>
            {editing
              ? <Input disabled value={editing.sceneCode} />
              : <SearchSelect value={sceneId} onChange={setSceneId} allLabel='请选择场景'
                  options={(scenes.data ?? []).filter((s) => s.taskType !== 'embedding').map((s) => ({ value: String(s.id), label: s.name, hint: s.sceneCode, tag: <SceneTypeBadge type={s.taskType} /> }))} />}
          </Field>
          <Field label='描述'><Textarea rows={3} {...register('description')} /></Field>
        </form>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button type='submit' form='dataset-form' disabled={save.isPending}>保存</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function EvalDatasets() {
  const qc = useQueryClient()
  const ws = useWorkspaceId()
  const key = ['eval-datasets', ws]
  const { data, isLoading } = useQuery({ queryKey: key, queryFn: () => evalDatasetApi.list(), enabled: ws != null })
  // 接口一次返回全部评测集（工作空间内数量有限，评测任务页也依赖完整列表），故前端分页
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(20)
  const total = data?.length ?? 0
  const totalPages = Math.max(1, Math.ceil(total / pageSize))
  const curPage = Math.min(page, totalPages)
  const rows = data?.slice((curPage - 1) * pageSize, curPage * pageSize)
  const scenes = useQuery({ queryKey: ['scenes', ws], queryFn: sceneApi.list, enabled: ws != null })
  const [target, setTarget] = useState<EvalDataset | 'new' | null>(null)
  const [removing, setRemoving] = useState<EvalDataset | null>(null)
  const remove = useMutation({
    mutationFn: (id: number) => evalDatasetApi.remove(id),
    onSuccess: () => { toast.success('已删除'); setRemoving(null); qc.invalidateQueries({ queryKey: key }) },
  })

  return (
    <PageShell fixed
      title='评测集'
      description='一组固化的输入样本（可含期望输出），独立于请求日志存在；可由历史调用筛选或 Excel 导入创建，用于回放评测。'
      actions={<Button disabled={ws == null} onClick={() => setTarget('new')}><Plus />新建评测集</Button>}
    >
      <WorkspaceGate>
        <TableScroll>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>名称</TableHead>
                <TableHead>绑定场景</TableHead>
                <TableHead className='text-end'>条目数</TableHead>
                <TableHead>创建人</TableHead>
                <TableHead>创建时间</TableHead>
                <TableHead className='text-end'>操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {isLoading && <TableRow><TableCell colSpan={6} className='h-24 text-center text-muted-foreground'>加载中…</TableCell></TableRow>}
              {data?.length === 0 && <TableRow><TableCell colSpan={6} className='h-24 text-center text-muted-foreground'>暂无评测集</TableCell></TableRow>}
              {rows?.map((d) => (
                <TableRow key={d.id}>
                  <TableCell className='font-medium'>{d.name}</TableCell>
                  <TableCell>
                    {(() => {
                      const sc = scenes.data?.find((x) => x.sceneCode === d.sceneCode)
                      return (
                        <div className='flex items-center gap-1.5'>
                          {sc && <SceneTypeBadge type={sc.taskType} className='shrink-0 px-1.5 py-0 text-[10px]' />}
                          <div className='min-w-0'>
                            {sc && <div className='text-sm'>{sc.name}</div>}
                            <div className='font-mono text-xs text-muted-foreground'>{d.sceneCode}</div>
                          </div>
                        </div>
                      )
                    })()}
                  </TableCell>
                  <TableCell className='text-end tabular-nums'>{d.itemCount}</TableCell>
                  <TableCell>{d.createdBy}</TableCell>
                  <TableCell>{fmtTime(d.createdAt)}</TableCell>
                  <TableCell className='space-x-1 text-end'>
                    <Button variant='ghost' size='sm' asChild>
                      <Link to='/eval-datasets/$datasetId' params={{ datasetId: String(d.id) }}>条目管理</Link>
                    </Button>
                    <Button variant='ghost' size='sm' asChild>
                      <Link to='/eval-tasks/new' search={{ datasetId: d.id }}>发起评测</Link>
                    </Button>
                    <Button variant='ghost' size='sm' onClick={() => setTarget(d)}>编辑</Button>
                    <Button variant='ghost' size='sm' className='text-destructive' onClick={() => setRemoving(d)}>删除</Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableScroll>
        <TablePagination total={total} page={curPage} pageSize={pageSize} onChange={(p, n) => { setPage(p); setPageSize(n) }} />
        <DatasetDialog target={target} onClose={() => setTarget(null)} onSaved={() => qc.invalidateQueries({ queryKey: key })} />
        <ConfirmDialog
          open={!!removing}
          onOpenChange={(o) => !o && setRemoving(null)}
          title='删除评测集'
          desc={`确定删除「${removing?.name}」吗？已有的评测任务结果不受影响。`}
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
