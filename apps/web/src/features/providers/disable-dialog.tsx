import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { toast } from 'sonner'
import { modelApi, sceneApi, type ModelSceneUsage } from '@/api/client'
import type { Model, SceneTaskType } from '@/api/types'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { TableScroll } from '@/components/table-scroll'
import { VersionDialog, type VersionDialogState } from '@/features/scenes/version-dialog'

type EditTarget = { sceneId: number; taskType: SceneTaskType; latestVersionId: number; state: VersionDialogState }

/**
 * 停用/删除前的占用提示：表格列出被场景当前生效版本使用的位置，可直接去修改，并支持重新检查。
 * action 为「删除」时有占用不允许强制继续。
 */
export function DisableDialog({
  models, usage, onUsageChange, onClose, onConfirm, confirming, subject = '模型', action = '停用',
}: {
  subject?: string
  action?: '停用' | '删除'
  models: Model[]
  usage: ModelSceneUsage[]
  onUsageChange: (usage: ModelSceneUsage[]) => void
  onClose: () => void
  onConfirm: () => void
  confirming: boolean
}) {
  const [edit, setEdit] = useState<EditTarget | null>(null)
  const nameOf = (id: number) => models.find((m) => m.id === id)?.name ?? String(id)

  const recheck = useMutation({
    mutationFn: () => modelApi.sceneUsage(models.map((m) => m.id)),
    onSuccess: (u) => {
      onUsageChange(u)
      if (u.length === 0) toast.success(`已无场景占用，可以${action}`)
      else toast.warning(`仍有 ${u.length} 处占用`)
    },
  })

  const openEdit = useMutation({
    mutationFn: async (u: ModelSceneUsage) => {
      const versions = await sceneApi.versions(u.sceneId)
      const base = versions.find((v) => v.id === u.versionId)
      if (!base) throw new Error('版本不存在')
      return { u, base, latest: versions[0]?.id ?? 0 }
    },
    onSuccess: ({ u, base, latest }) =>
      setEdit({ sceneId: u.sceneId, taskType: u.taskType as SceneTaskType, latestVersionId: latest, state: { mode: 'edit', base } }),
    onError: (e) => toast.error(e instanceof Error ? e.message : '加载版本失败'),
  })

  const clear = usage.length === 0
  return (
    <>
      <Dialog open onOpenChange={(o) => !o && onClose()}>
        <DialogContent className='sm:max-w-3xl'>
          <DialogHeader>
            <DialogTitle>{action}{subject}</DialogTitle>
            <DialogDescription>
              {clear
                ? `已无场景占用，可以${action}。`
                : `以下模型正被场景的当前生效版本使用，${action}后相关场景调用可能失败。可先修改版本换用其他模型，再点「重试」重新检查。`}
            </DialogDescription>
          </DialogHeader>
          <TableScroll className='min-h-0 flex-none max-h-[70dvh]'>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>模型</TableHead>
                  <TableHead>场景</TableHead>
                  <TableHead>版本</TableHead>
                  <TableHead>用途</TableHead>
                  <TableHead className='text-end'>操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {clear && (
                  <TableRow><TableCell colSpan={5} className='h-16 text-center text-muted-foreground'>暂无占用</TableCell></TableRow>
                )}
                {usage.map((u) => (
                  <TableRow key={`${u.modelId}-${u.versionId}-${u.fallback}`}>
                    <TableCell className='font-medium'>{nameOf(u.modelId)}</TableCell>
                    <TableCell>
                      <div>{u.sceneName}</div>
                      <div className='font-mono text-xs text-muted-foreground'>{u.sceneCode}</div>
                    </TableCell>
                    <TableCell>v{u.versionNo}</TableCell>
                    <TableCell><Badge variant={u.fallback ? 'outline' : 'secondary'}>{u.fallback ? '降级模型' : '主模型'}</Badge></TableCell>
                    <TableCell className='text-end'>
                      <Button size='sm' variant='outline' onClick={() => openEdit.mutate(u)}>
                        去修改
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </TableScroll>
          <DialogFooter>
            <Button variant='outline' onClick={onClose}>取消</Button>
            <Button variant='outline' disabled={recheck.isPending} onClick={() => recheck.mutate()}>
              {recheck.isPending && <Loader2 className='animate-spin' />}
              重试
            </Button>
            {(clear || action === '停用') && (
              <Button variant={clear ? 'default' : 'destructive'} disabled={confirming} onClick={onConfirm}>
                {confirming && <Loader2 className='animate-spin' />}
                {clear ? action : `仍然${action}`}
              </Button>
            )}
          </DialogFooter>
        </DialogContent>
      </Dialog>
      {edit && (
        <VersionDialog
          sceneId={edit.sceneId}
          taskType={edit.taskType}
          latestVersionId={edit.latestVersionId}
          state={edit.state}
          onClose={() => setEdit(null)}
          onSaved={() => recheck.mutate()}
        />
      )}
    </>
  )
}
