import { z } from 'zod'
import { useForm, useWatch } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Eye, EyeOff } from 'lucide-react'
import { toast } from 'sonner'
import { providerApi } from '@/api/client'
import type { Provider } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Field } from '@/components/form-field'
import { useAuthStore } from '@/stores/auth-store'

const schema = z.object({
  name: z.string().trim().min(1, '请输入名称'),
  type: z.enum(['openai_compatible', 'anthropic']),
  baseUrl: z.string().url('请输入合法的 http(s) 地址'),
  credential: z.string().optional(),
})
type Values = z.infer<typeof schema>

export function ProviderDialog({
  target,
  onClose,
  onSaved,
}: {
  target: Provider | 'new' | null
  onClose: () => void
  onSaved: (p: Provider, connectionChanged: boolean) => void
}) {
  const editing = target && target !== 'new' ? target : null
  const { register, handleSubmit, setValue, control, formState: { errors } } = useForm<Values>({
    resolver: zodResolver(schema),
    values: {
      name: editing?.name ?? '',
      type: (editing?.type as Values['type']) ?? 'openai_compatible',
      baseUrl: editing?.baseUrl ?? '',
      credential: '',
    },
  })
  const isSuper = useAuthStore((s) => !!s.auth.user?.isSuper)
  // 超级管理员点击查看后，明文以占位符形式展示，不写入表单值，避免保存时被当作凭证变更
  const [revealed, setRevealed] = useState<{ id: number; value: string } | null>(null)
  const shown = editing && revealed?.id === editing.id ? revealed.value : null
  const reveal = useMutation({
    mutationFn: (id: number) => providerApi.credential(id),
    onSuccess: (r, id) => setRevealed({ id, value: r.credential }),
  })
  const typeValue = useWatch({ control, name: 'type' })
  const save = useMutation({
    mutationFn: (v: Values) =>
      editing
        ? providerApi.update(editing.id, { name: v.name, baseUrl: v.baseUrl, credential: v.credential })
        : providerApi.create(v),
    onSuccess: (p, v) => {
      toast.success('已保存')
      // 编辑时接入地址、凭证都没变,则无需刷新模型
      const connectionChanged = !editing || v.baseUrl !== editing.baseUrl || !!v.credential?.trim()
      onSaved(p, connectionChanged)
      onClose()
    },
  })
  return (
    <Dialog open={!!target} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader><DialogTitle>{editing ? '编辑供应商' : '新建供应商'}</DialogTitle></DialogHeader>
        <form id='provider-form' onSubmit={handleSubmit((v) => save.mutate(v))} className='space-y-4'>
          <Field label='名称' required error={errors.name?.message}>
            <Input placeholder='如 DeepSeek' {...register('name')} />
          </Field>
          <Field label='协议类型' required hint={editing ? '创建后不可修改' : undefined}>
            <Select disabled={!!editing} value={typeValue} onValueChange={(v) => setValue('type', v as Values['type'])}>
              <SelectTrigger className='w-full'><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value='openai_compatible'>OpenAI 兼容</SelectItem>
                <SelectItem value='anthropic'>Anthropic</SelectItem>
              </SelectContent>
            </Select>
          </Field>
          <Field label='接入地址' required error={errors.baseUrl?.message} hint='如 https://api.deepseek.com/v1（Anthropic 如 https://api.anthropic.com）'>
            <Input placeholder='https://…' {...register('baseUrl')} />
          </Field>
          <Field label='凭证（API Key）' hint={editing ? '留空表示不修改' : '一期明文存储，接口不回显'}>
            <div className='relative'>
              <Input
                type={shown ? 'text' : 'password'}
                autoComplete='off'
                className={isSuper && editing?.credentialSet ? 'pe-10' : undefined}
                placeholder={shown ?? (editing?.credentialSet ? editing.credentialMasked : 'sk-…')}
                {...register('credential')}
              />
              {isSuper && editing?.credentialSet && (
                <Button
                  type='button'
                  size='icon'
                  variant='ghost'
                  disabled={reveal.isPending}
                  className='absolute inset-e-1 top-1/2 h-6 w-6 -translate-y-1/2 text-muted-foreground'
                  onClick={() => (shown ? setRevealed(null) : reveal.mutate(editing.id))}
                >
                  {shown ? <Eye size={18} /> : <EyeOff size={18} />}
                  <span className='sr-only'>{shown ? '隐藏密钥' : '查看密钥'}</span>
                </Button>
              )}
            </div>
          </Field>
        </form>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button type='submit' form='provider-form' disabled={save.isPending}>保存</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
