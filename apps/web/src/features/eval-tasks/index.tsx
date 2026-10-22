import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Plus } from 'lucide-react'
import { toast } from 'sonner'
import { evalTaskApi } from '@/api/client'
import type { EvalTask } from '@/api/types'
import { useWorkspaceId } from '@/hooks/use-workspace'
import { fmtTime } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { PageShell } from '@/components/page-shell'
import { WorkspaceGate } from '@/components/workspace-gate'
import { ProgressBar, TaskStatusBadge } from './status'

const PAGE_SIZE = 20

export function EvalTasks() {
  const qc = useQueryClient()
  const ws = useWorkspaceId()
  const [page, setPage] = useState(1)
  const key = ['eval-tasks', ws, page]
  const { data, isLoading } = useQuery({
    queryKey: key,
    queryFn: () => evalTaskApi.list({ page, pageSize: PAGE_SIZE }),
    enabled: ws != null,
    refetchInterval: (q) => (q.state.data?.items.some((t) => t.status === 'running' || t.status === 'pending') ? 3000 : false),
  })
  const [removing, setRemoving] = useState<EvalTask | null>(null)
  const refresh = () => qc.invalidateQueries({ queryKey: ['eval-tasks', ws] })
  const start = useMutation({ mutationFn: (id: number) => evalTaskApi.start(id), onSuccess: () => { toast.success('已启动'); refresh() } })
  const cancel = useMutation({ mutationFn: (id: number) => evalTaskApi.cancel(id), onSuccess: () => { toast.success('已取消'); refresh() } })
  const remove = useMutation({
    mutationFn: (id: number) => evalTaskApi.remove(id),
    onSuccess: () => { toast.success('已删除'); setRemoving(null); refresh() },
  })
  const totalPages = Math.max(1, Math.ceil((data?.total ?? 0) / PAGE_SIZE))

  return (
    <PageShell
      title='评测任务'
      description='用候选配置回放评测集，与基线对比质量、通过率、延迟与 token，通过后手动发布为 Scene 新版本。评测调用不写入线上日志与用量统计。'
      actions={<Button asChild disabled={ws == null}><Link to='/eval-tasks/new' search={{}}><Plus />新建评测任务</Link></Button>}
    >
      <WorkspaceGate>
        <div className='rounded-md border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>名称</TableHead>
                <TableHead>评测集 / Scene</TableHead>
                <TableHead>状态</TableHead>
                <TableHead>进度</TableHead>
                <TableHead>创建人</TableHead>
                <TableHead>创建时间</TableHead>
                <TableHead className='text-end'>操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {isLoading && <TableRow><TableCell colSpan={7} className='h-24 text-center text-muted-foreground'>加载中…</TableCell></TableRow>}
              {data?.items.length === 0 && <TableRow><TableCell colSpan={7} className='h-24 text-center text-muted-foreground'>暂无评测任务</TableCell></TableRow>}
              {data?.items.map((t) => (
                <TableRow key={t.id}>
                  <TableCell className='font-medium'>{t.name}</TableCell>
                  <TableCell>{t.datasetName}<div className='font-mono text-xs text-muted-foreground'>{t.sceneCode}</div></TableCell>
                  <TableCell><TaskStatusBadge status={t.status} /></TableCell>
                  <TableCell><ProgressBar done={t.doneCount} total={t.totalCount} /></TableCell>
                  <TableCell>{t.createdBy}</TableCell>
                  <TableCell>{fmtTime(t.createdAt)}</TableCell>
                  <TableCell className='space-x-1 text-end'>
                    <Button variant='ghost' size='sm' asChild>
                      <Link to='/eval-tasks/$taskId' params={{ taskId: String(t.id) }}>详情</Link>
                    </Button>
                    {t.status === 'pending' && <Button variant='ghost' size='sm' disabled={start.isPending} onClick={() => start.mutate(t.id)}>启动</Button>}
                    {(t.status === 'pending' || t.status === 'running') && <Button variant='ghost' size='sm' onClick={() => cancel.mutate(t.id)}>取消</Button>}
                    {t.status !== 'running' && <Button variant='ghost' size='sm' className='text-destructive' onClick={() => setRemoving(t)}>删除</Button>}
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
        <ConfirmDialog
          open={!!removing}
          onOpenChange={(o) => !o && setRemoving(null)}
          title='删除评测任务'
          desc={`确定删除「${removing?.name}」吗？其回放结果与回放记录将被一并物理删除，且不可恢复。`}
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
