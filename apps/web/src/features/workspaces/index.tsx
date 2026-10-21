import { useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Plus } from 'lucide-react'
import { toast } from 'sonner'
import { workspaceApi } from '@/api/client'
import type { Workspace } from '@/api/types'
import { useWorkspaces, workspacesKey } from '@/hooks/use-workspace'
import { fmtTime } from '@/lib/format'
import { useWorkspaceStore } from '@/stores/workspace-store'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Field } from '@/components/form-field'
import { PageShell } from '@/components/page-shell'

const schema = z.object({
  code: z
    .string()
    .regex(/^[a-z0-9][a-z0-9_-]{1,62}$/, '2~63 位小写字母、数字、下划线或连字符，且以字母或数字开头'),
  name: z.string().trim().min(1, '请输入名称'),
})
type Values = z.infer<typeof schema>

function WorkspaceDialog({
  target,
  onClose,
}: {
  target: Workspace | 'new' | null
  onClose: () => void
}) {
  const qc = useQueryClient()
  const editing = target && target !== 'new' ? target : null
  const { register, handleSubmit, formState: { errors } } = useForm<Values>({
    resolver: zodResolver(schema),
    values: { code: editing?.code ?? '', name: editing?.name ?? '' },
  })
  const save = useMutation({
    mutationFn: (v: Values) =>
      editing ? workspaceApi.update(editing.id, v.name) : workspaceApi.create(v.code, v.name),
    onSuccess: () => {
      toast.success(editing ? '已保存' : '工作空间已创建')
      qc.invalidateQueries({ queryKey: workspacesKey })
      onClose()
    },
  })
  return (
    <Dialog open={!!target} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle>{editing ? '编辑工作空间' : '新建工作空间'}</DialogTitle>
        </DialogHeader>
        <form id='ws-form' onSubmit={handleSubmit((v) => save.mutate(v))} className='space-y-4'>
          <Field label='编码' required error={errors.code?.message} hint='创建后不可修改'>
            <Input disabled={!!editing} placeholder='如 team-a' {...register('code')} />
          </Field>
          <Field label='名称' required error={errors.name?.message}>
            <Input placeholder='如 A 团队' {...register('name')} />
          </Field>
        </form>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button type='submit' form='ws-form' disabled={save.isPending}>保存</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function Workspaces() {
  const qc = useQueryClient()
  const { data, isLoading } = useWorkspaces()
  const { workspaceId, setWorkspaceId } = useWorkspaceStore()
  const [target, setTarget] = useState<Workspace | 'new' | null>(null)
  const [removing, setRemoving] = useState<Workspace | null>(null)

  const remove = useMutation({
    mutationFn: (id: number) => workspaceApi.remove(id),
    onSuccess: () => {
      toast.success('已删除')
      qc.invalidateQueries({ queryKey: workspacesKey })
      setRemoving(null)
    },
  })

  return (
    <PageShell
      title='工作空间管理'
      description='工作空间是数据隔离的最小单元，Scene、API Key、日志与用量都归属于某个工作空间。'
      actions={<Button onClick={() => setTarget('new')}><Plus />新建工作空间</Button>}
    >
      <div className='rounded-md border'>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>名称</TableHead>
              <TableHead>编码</TableHead>
              <TableHead>创建人</TableHead>
              <TableHead>创建时间</TableHead>
              <TableHead className='text-end'>操作</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {isLoading && (
              <TableRow><TableCell colSpan={5} className='h-24 text-center text-muted-foreground'>加载中…</TableCell></TableRow>
            )}
            {data?.length === 0 && (
              <TableRow><TableCell colSpan={5} className='h-24 text-center text-muted-foreground'>暂无工作空间，请先新建</TableCell></TableRow>
            )}
            {data?.map((w) => (
              <TableRow key={w.id}>
                <TableCell className='font-medium'>
                  {w.name} {w.id === workspaceId && <Badge className='ms-2'>当前</Badge>}
                </TableCell>
                <TableCell className='font-mono text-sm'>{w.code}</TableCell>
                <TableCell>{w.createdBy}</TableCell>
                <TableCell>{fmtTime(w.createdAt)}</TableCell>
                <TableCell className='space-x-1 text-end'>
                  {w.id !== workspaceId && (
                    <Button variant='ghost' size='sm' onClick={() => setWorkspaceId(w.id)}>切换到此</Button>
                  )}
                  <Button variant='ghost' size='sm' onClick={() => setTarget(w)}>编辑</Button>
                  <Button variant='ghost' size='sm' className='text-destructive' onClick={() => setRemoving(w)}>删除</Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>

      <WorkspaceDialog target={target} onClose={() => setTarget(null)} />
      <ConfirmDialog
        open={!!removing}
        onOpenChange={(o) => !o && setRemoving(null)}
        title='删除工作空间'
        desc={`确定删除工作空间「${removing?.name}」吗？这是逻辑删除，其下数据不再可见。`}
        confirmText='删除'
        cancelBtnText='取消'
        destructive
        isLoading={remove.isPending}
        handleConfirm={() => removing && remove.mutate(removing.id)}
      />
    </PageShell>
  )
}
