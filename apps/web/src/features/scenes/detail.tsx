import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Eye, GitCompare, MoreHorizontal, Plus } from 'lucide-react'
import { toast } from 'sonner'
import { modelApi, providerApi, sceneApi } from '@/api/client'
import { type SceneVersion } from '@/api/types'
import { SceneTypeBadge } from './scene-type-badge'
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
import { SceneConfigSheet } from '@/features/call-logs/scene-config'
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
  const activationsKey = ['scene-activations', ws, sceneId]
  const activations = useQuery({ queryKey: activationsKey, queryFn: () => sceneApi.activations(sceneId), enabled: ws != null })
  const models = useQuery({ queryKey: ['models', ws], queryFn: () => modelApi.list() })
  const providers = useQuery({ queryKey: ['providers', ws], queryFn: providerApi.list })

  const [dialog, setDialog] = useState<VersionDialogState | null>(null)
  const [confirm, setConfirm] = useState<Confirm>(null)
  const [selected, setSelected] = useState<number[]>([])
  const [comparing, setComparing] = useState(false)
  const [viewing, setViewing] = useState<SceneVersion | null>(null)

  const modelName = (id?: number | null) => {
    if (!id) return '-'
    const m = models.data?.find((x) => x.id === id)
    if (!m) return `#${id}`
    const p = providers.data?.find((x) => x.id === m.providerId)
    return p ? `${p.name} / ${m.name}` : m.name
  }
  const refresh = () => {
    qc.invalidateQueries({ queryKey: sceneKey })
    qc.invalidateQueries({ queryKey: versionsKey })
    qc.invalidateQueries({ queryKey: activationsKey })
  }
  const act = useMutation({
    mutationFn: (c: NonNullable<Confirm>) =>
      c.kind === 'activate' ? sceneApi.activate(sceneId, c.v.id) : sceneApi.archive(sceneId, c.v.id),
    onSuccess: (_, c) => {
      toast.success(c.kind === 'activate' ? `v${c.v.versionNo} 已激活` : `v${c.v.versionNo} 已归档`)
      setConfirm(null)
      refresh()
    },
    onError: () => setConfirm(null),
  })

  const activeId = scene.data?.activeVersionId
  const latestId = versions.data?.[0]?.id
  const firstNo = versions.data?.[versions.data.length - 1]?.versionNo
  const verLabel = (id?: number | null) => {
    if (!id) return '无'
    const v = versions.data?.find((x) => x.id === id)
    return v ? `v${v.versionNo}` : `#${id}`
  }
  const toggleSelect = (id: number) =>
    setSelected((s) => (s.includes(id) ? s.filter((x) => x !== id) : [...s.slice(-1), id]))

  return (
    <PageShell
      backTo='/scenes'
      title={scene.data ? `${scene.data.name}` : '场景'}
      description={scene.data ? <><span className='font-mono'>{scene.data.sceneCode}</span><SceneTypeBadge type={scene.data.taskType} className='ms-2' /></> : undefined}
      actions={
        <>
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
                      {v.id !== activeId && v.status !== 'archived' && (
                        <Button variant='outline' size='sm' className='ms-2 h-6 px-2 text-xs' onClick={() => setConfirm({ kind: 'activate', v })}>
                          激活此版本
                        </Button>
                      )}
                    </TableCell>
                    <TableCell className='text-sm'>
                      {modelName(v.modelId)}
                      {v.fallbackModelId && <span className='text-muted-foreground'> → {modelName(v.fallbackModelId)}</span>}
                    </TableCell>
                    <TableCell className='max-w-64 text-sm'>
                      {v.remark && <div className='truncate'>{v.remark}</div>}
                      <div className='truncate text-xs text-muted-foreground'>
                        {v.changedFields?.length ? `变更：${v.changedFields.join('、')}` : v.versionNo === firstNo ? '首个版本' : '与上一版本内容一致'}
                      </div>
                    </TableCell>
                    <TableCell className='whitespace-nowrap text-sm'>{v.createdBy} · {fmtTime(v.createdAt)}</TableCell>
                    <TableCell className='space-x-1 whitespace-nowrap text-end'>
                      <Button variant='ghost' size='sm' onClick={() => setViewing(v)}>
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

        <Card className='mt-4'>
          <CardHeader><CardTitle className='text-base'>生效历史</CardTitle></CardHeader>
          <CardContent>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>切换</TableHead>
                  <TableHead>类型</TableHead>
                  <TableHead>操作人</TableHead>
                  <TableHead>时间</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {activations.data?.length === 0 && (
                  <TableRow><TableCell colSpan={4} className='h-16 text-center text-muted-foreground'>暂无切换记录</TableCell></TableRow>
                )}
                {activations.data?.map((a) => {
                  const from = versions.data?.find((x) => x.id === a.fromVersionId)
                  const to = versions.data?.find((x) => x.id === a.toVersionId)
                  const kind = !a.fromVersionId ? '首次激活' : from && to && to.versionNo < from.versionNo ? '回退' : '升级'
                  return (
                    <TableRow key={a.id}>
                      <TableCell className='whitespace-nowrap font-medium'>{verLabel(a.fromVersionId)} → {verLabel(a.toVersionId)}</TableCell>
                      <TableCell>{kind}</TableCell>
                      <TableCell>{a.operator}</TableCell>
                      <TableCell className='whitespace-nowrap text-sm'>{fmtTime(a.createdAt)}</TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          </CardContent>
        </Card>

        <VersionDialog sceneId={sceneId} taskType={scene.data?.taskType ?? 'chat'} latestVersionId={versions.data ? (latestId ?? 0) : undefined} state={dialog} onClose={() => setDialog(null)} onSaved={refresh} />
        <SceneConfigSheet
          open={!!viewing}
          onClose={() => setViewing(null)}
          onEdit={(v) => { setViewing(null); setDialog({ mode: 'edit', base: v }) }}
          sceneId={sceneId}
          versionId={viewing?.id ?? 0}
          sceneCode={scene.data?.sceneCode ?? ''}
          modelName={(id) => modelName(id)}
        />
        <CompareDialog open={comparing} sceneId={sceneId} ids={selected} modelName={modelName} onClose={() => setComparing(false)} />
        <ConfirmDialog
          open={!!confirm}
          onOpenChange={(o) => !o && setConfirm(null)}
          title={confirm?.kind === 'activate' ? '激活版本' : '归档版本'}
          desc={
            confirm?.kind === 'activate'
              ? `激活 v${confirm.v.versionNo}，之后新的调用立即使用该版本，并记录一条切换事件。`
              : `归档 v${confirm?.v.versionNo} 后不能再设为生效。已被请求日志引用的版本只能归档，不能删除。`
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
