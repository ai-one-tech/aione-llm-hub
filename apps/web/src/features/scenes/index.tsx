import { useState } from 'react'
import { z } from 'zod'
import { Controller, useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Copy, FlaskConical, MoreHorizontal, Pencil, Plus, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { sceneApi } from '@/api/client'
import { SCENE_TASK_LABEL, type Scene, type SceneTaskType } from '@/api/types'
import { useWorkspaceId } from '@/hooks/use-workspace'
import { fmtTime } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Field } from '@/components/form-field'
import { PageShell } from '@/components/page-shell'
import { WorkspaceGate } from '@/components/workspace-gate'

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

export function Scenes() {
  const qc = useQueryClient()
  const ws = useWorkspaceId()
  const key = ['scenes', ws]
  const { data, isLoading } = useQuery({ queryKey: key, queryFn: sceneApi.list, enabled: ws != null })
  const [target, setTarget] = useState<Scene | 'new' | null>(null)
  const copy = useMutation({
    mutationFn: (id: number) => sceneApi.copy(id),
    onSuccess: (s) => { toast.success(`已复制为「${s.sceneCode}」`); qc.invalidateQueries({ queryKey: key }) },
  })
  const [removing, setRemoving] = useState<Scene | null>(null)
  const remove = useMutation({
    mutationFn: (id: number) => sceneApi.remove(id),
    onSuccess: () => { toast.success('已删除'); setRemoving(null); qc.invalidateQueries({ queryKey: key }) },
  })

  return (
    <PageShell
      title='场景'
      description='业务只认 sceneCode；提示词（推理）、模型与参数以不可变版本管理，可随时激活任一历史版本，每次切换都会留下记录。'
      actions={<Button disabled={ws == null} onClick={() => setTarget('new')}><Plus />新建场景</Button>}
    >
      <WorkspaceGate>
        <div className='rounded-md border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>场景编码</TableHead>
                <TableHead>名称</TableHead>
                <TableHead>类型</TableHead>
                <TableHead>生效版本</TableHead>
                <TableHead>最近切换</TableHead>
                <TableHead>创建人</TableHead>
                <TableHead className='text-end'>操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {isLoading && <TableRow><TableCell colSpan={7} className='h-24 text-center text-muted-foreground'>加载中…</TableCell></TableRow>}
              {data?.length === 0 && <TableRow><TableCell colSpan={7} className='h-24 text-center text-muted-foreground'>暂无场景</TableCell></TableRow>}
              {data?.map((s) => (
                <TableRow key={s.id}>
                  <TableCell className='font-mono text-sm'>{s.sceneCode}</TableCell>
                  <TableCell className='font-medium'>{s.name}</TableCell>
                  <TableCell><Badge variant='outline'>{SCENE_TASK_LABEL[s.taskType] ?? s.taskType}</Badge></TableCell>
                  <TableCell>
                    {s.activeVersionId ? <Badge>已生效</Badge> : <Badge variant='outline'>未生效</Badge>}
                  </TableCell>
                  <TableCell>{s.activatedAt ? `${s.activatedBy} · ${fmtTime(s.activatedAt)}` : '-'}</TableCell>
                  <TableCell>{s.createdBy}</TableCell>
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
        </div>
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
    </PageShell>
  )
}
