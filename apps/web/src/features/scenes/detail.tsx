import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { ArrowLeft, Eye, GitCompare, MoreHorizontal, Plus } from 'lucide-react'
import { toast } from 'sonner'
import { modelApi, sceneApi } from '@/api/client'
import type { SceneVersion } from '@/api/types'
import { useWorkspaceId } from '@/hooks/use-workspace'
import { fmtTime } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { PageShell } from '@/components/page-shell'
import { StatusBadge } from '@/components/status-badge'
import { WorkspaceGate } from '@/components/workspace-gate'
import { CompareDialog } from './compare-dialog'
import { VersionDialog, type VersionDialogState } from './version-dialog'

type Confirm = { kind: 'activate' | 'archive'; v: SceneVersion } | null

export function SceneDetail({ sceneId }: { sceneId: number }) {
  const qc = useQueryClient()
  const ws = useWorkspaceId()
  const sceneKey = ['scene', ws, sceneId]
  const versionsKey = ['scene-versions', ws, sceneId]
  const scene = useQuery({ queryKey: sceneKey, queryFn: () => sceneApi.get(sceneId), enabled: ws != null })
  const versions = useQuery({ queryKey: versionsKey, queryFn: () => sceneApi.versions(sceneId), enabled: ws != null })
  const models = useQuery({ queryKey: ['models'], queryFn: () => modelApi.list() })

  const [dialog, setDialog] = useState<VersionDialogState | null>(null)
  const [confirm, setConfirm] = useState<Confirm>(null)
  const [selected, setSelected] = useState<number[]>([])
  const [comparing, setComparing] = useState(false)

  const modelName = (id?: number | null) => (id ? (models.data?.find((m) => m.id === id)?.name ?? `#${id}`) : '-')
  const refresh = () => {
    qc.invalidateQueries({ queryKey: sceneKey })
    qc.invalidateQueries({ queryKey: versionsKey })
  }
  const act = useMutation({
    mutationFn: (c: NonNullable<Confirm>) =>
      c.kind === 'activate' ? sceneApi.activate(sceneId, c.v.id) : sceneApi.archive(sceneId, c.v.id),
    onSuccess: (_, c) => {
      toast.success(c.kind === 'activate' ? `v${c.v.versionNo} 已生效` : `v${c.v.versionNo} 已归档`)
      setConfirm(null)
      refresh()
    },
    onError: () => setConfirm(null),
  })

  const activeId = scene.data?.activeVersionId
  const toggleSelect = (id: number) =>
    setSelected((s) => (s.includes(id) ? s.filter((x) => x !== id) : [...s.slice(-1), id]))

  return (
    <PageShell
      title={scene.data ? `${scene.data.name}` : 'Scene'}
      description={scene.data ? <span className='font-mono'>{scene.data.sceneCode}</span> : undefined}
      actions={
        <>
          <Button variant='outline' asChild><Link to='/scenes'><ArrowLeft />返回</Link></Button>
          <Button variant='outline' disabled={selected.length !== 2} onClick={() => setComparing(true)}>
            <GitCompare />对比所选（{selected.length}/2）
          </Button>
          <Button onClick={() => setDialog({ mode: 'create' })}><Plus />新建版本</Button>
        </>
      }
    >
      <WorkspaceGate>
        {scene.data?.description && (
          <p className='mb-4 text-sm text-muted-foreground'>{scene.data.description}</p>
        )}
        <Card>
          <CardHeader><CardTitle className='text-base'>版本列表</CardTitle></CardHeader>
          <CardContent>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className='w-10' />
                  <TableHead>版本</TableHead>
                  <TableHead>模型 / 降级</TableHead>
                  <TableHead>备注</TableHead>
                  <TableHead>创建</TableHead>
                  <TableHead className='text-end'>操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {versions.data?.length === 0 && (
                  <TableRow><TableCell colSpan={6} className='h-20 text-center text-muted-foreground'>暂无版本，请先新建</TableCell></TableRow>
                )}
                {versions.data?.map((v) => (
                  <TableRow key={v.id}>
                    <TableCell>
                      <input type='checkbox' aria-label={`选择 v${v.versionNo}`} checked={selected.includes(v.id)} onChange={() => toggleSelect(v.id)} />
                    </TableCell>
                    <TableCell className='whitespace-nowrap font-medium'>
                      v{v.versionNo}
                      {v.id === activeId && <Badge className='ms-2'>生效中</Badge>}
                      {v.status === 'archived' && <span className='ms-2'><StatusBadge status='archived' /></span>}
                    </TableCell>
                    <TableCell className='text-sm'>
                      {modelName(v.modelId)}
                      {v.fallbackModelId && <span className='text-muted-foreground'> → {modelName(v.fallbackModelId)}</span>}
                    </TableCell>
                    <TableCell className='max-w-48 truncate'>{v.remark || '-'}</TableCell>
                    <TableCell className='whitespace-nowrap text-sm'>{v.createdBy} · {fmtTime(v.createdAt)}</TableCell>
                    <TableCell className='space-x-1 whitespace-nowrap text-end'>
                      <Button variant='ghost' size='sm' onClick={() => setDialog({ mode: 'view', base: v })}>
                        <Eye />查看
                      </Button>
                      <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                          <Button variant='ghost' size='icon' className='size-8' aria-label='更多操作'>
                            <MoreHorizontal />
                          </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align='end'>
                          {v.status !== 'archived' && (
                            <DropdownMenuItem onClick={() => setDialog({ mode: 'edit', base: v })}>修改</DropdownMenuItem>
                          )}
                          <DropdownMenuItem onClick={() => setDialog({ mode: 'derive', base: v })}>基于此新建</DropdownMenuItem>
                          {v.id !== activeId && v.status !== 'archived' && (
                            <DropdownMenuItem onClick={() => setConfirm({ kind: 'activate', v })}>
                              {activeId && v.versionNo < (versions.data?.find((x) => x.id === activeId)?.versionNo ?? 0) ? '回滚到此' : '设为生效'}
                            </DropdownMenuItem>
                          )}
                          {v.id !== activeId && v.status !== 'archived' && (
                            <DropdownMenuItem onClick={() => setConfirm({ kind: 'archive', v })}>归档</DropdownMenuItem>
                          )}
                        </DropdownMenuContent>
                      </DropdownMenu>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </CardContent>
        </Card>

        <VersionDialog sceneId={sceneId} state={dialog} onClose={() => setDialog(null)} onSaved={refresh} />
        <CompareDialog open={comparing} sceneId={sceneId} ids={selected} modelName={modelName} onClose={() => setComparing(false)} />
        <ConfirmDialog
          open={!!confirm}
          onOpenChange={(o) => !o && setConfirm(null)}
          title={confirm?.kind === 'activate' ? '切换生效版本' : '归档版本'}
          desc={
            confirm?.kind === 'activate'
              ? `将 v${confirm.v.versionNo} 设为生效版本，切换后新的调用立即使用该版本。`
              : `归档 v${confirm?.v.versionNo} 后不能再设为生效。已被调用日志引用的版本只能归档，不能删除。`
          }
          confirmText='确定'
          cancelBtnText='取消'
          isLoading={act.isPending}
          handleConfirm={() => confirm && act.mutate(confirm)}
        />
      </WorkspaceGate>
    </PageShell>
  )
}
