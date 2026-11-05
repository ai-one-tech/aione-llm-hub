import { z } from 'zod'
import { Controller, useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Copy } from 'lucide-react'
import { toast } from 'sonner'
import { copyText } from '@/lib/clipboard'
import { apiKeyApi } from '@/api/client'
import { SceneTypeBadge } from '@/features/scenes/scene-type-badge'
import type { ApiKey } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/form-field'
import { MultiSelect } from '@/components/multi-select'

const schema = z.object({
  name: z.string().trim().min(1, '请输入名称'),
  expireAt: z.string(), // datetime-local，空表示永久
  whitelist: z.array(z.string()),
})
type Values = z.infer<typeof schema>

// datetime-local <-> RFC3339
const toLocalInput = (t?: string | null) => {
  if (!t) return ''
  const d = new Date(t)
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`
}

export function ApiKeyDialog({
  target,
  scenes,
  onClose,
  onSaved,
}: {
  target: ApiKey | 'new' | null
  scenes: { sceneCode: string; name: string; taskType: string }[]
  onClose: () => void
  onSaved: (createdId?: number) => void
}) {
  const editing = target && target !== 'new' ? target : null
  const { register, control, handleSubmit, formState: { errors } } = useForm<Values>({
    resolver: zodResolver(schema),
    values: {
      name: editing?.name ?? '',
      expireAt: toLocalInput(editing?.expireAt),
      whitelist: editing?.sceneWhitelist ?? [],
    },
  })
  const save = useMutation({
    mutationFn: (v: Values) => {
      const body = {
        name: v.name,
        expireAt: v.expireAt ? new Date(v.expireAt).toISOString() : null,
        sceneWhitelist: v.whitelist,
      }
      return editing ? apiKeyApi.update(editing.id, body) : apiKeyApi.create(body)
    },
    onSuccess: (r) => {
      toast.success(editing ? '已保存' : '虚拟密钥已创建')
      onSaved(editing ? undefined : r.id)
      onClose()
    },
  })
  return (
    <Dialog open={!!target} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader><DialogTitle>{editing ? '编辑虚拟密钥' : '创建虚拟密钥'}</DialogTitle></DialogHeader>
        <form id='key-form' onSubmit={handleSubmit((v) => save.mutate(v))} className='space-y-4'>
          <Field label='名称' required error={errors.name?.message}>
            <Input placeholder='如 订单系统' {...register('name')} />
          </Field>
          <Field label='过期时间' hint='留空表示永久有效'>
            <Input type='datetime-local' {...register('expireAt')} />
          </Field>
          <Field label='可调用场景' hint='只能从现有场景中选择；不选表示不限制，可调用工作空间内全部场景'>
            <Controller
              control={control}
              name='whitelist'
              render={({ field }) => (
                <MultiSelect
                  value={field.value}
                  onChange={field.onChange}
                  options={scenes.map((s) => ({ value: s.sceneCode, label: s.name, hint: s.sceneCode, tag: <SceneTypeBadge type={s.taskType} /> }))}
                  emptyLabel='不限制（全部场景）'
                  placeholder='搜索场景名称或编码…'
                />
              )}
            />
          </Field>
        </form>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button type='submit' form='key-form' disabled={save.isPending}>保存</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** 展示完整 Key（详情接口），可复制。 */
export function KeyRevealDialog({ id, onClose }: { id: number | null; onClose: () => void }) {
  const { data } = useQuery({
    queryKey: ['api-key-detail', id],
    queryFn: () => apiKeyApi.detail(id!),
    enabled: id != null,
    staleTime: 0,
    gcTime: 0, // 完整 Key 不长期留在缓存里
  })
  return (
    <Dialog open={id != null} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-lg'>
        <DialogHeader>
          <DialogTitle>虚拟密钥</DialogTitle>
          <DialogDescription>请妥善保管。调用时放在请求头 <code>Authorization: Bearer &lt;Key&gt;</code>。</DialogDescription>
        </DialogHeader>
        <div className='flex items-center gap-2'>
          <Input readOnly value={data?.key ?? '加载中…'} className='font-mono text-sm' />
          <Button
            variant='outline'
            disabled={!data}
            onClick={async () => { (await copyText(data!.key)) ? toast.success('已复制') : toast.error('复制失败，请手动复制') }}
          >
            <Copy />复制
          </Button>
        </div>
        <DialogFooter><Button onClick={onClose}>关闭</Button></DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
