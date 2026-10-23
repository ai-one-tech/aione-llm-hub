import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { toast } from 'sonner'
import { modelApi } from '@/api/client'
import type { Model } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/form-field'

const schema = z.object({
  name: z.string().trim().min(1, '请输入名称'),
  modelId: z.string().trim().min(1, '请输入上游模型标识'),
  contextLength: z.string().regex(/^\d*$/, '需为非负整数'),
  capabilities: z.string(),
})
type Values = z.infer<typeof schema>

export function ModelDialog({
  target,
  providerId,
  onClose,
  onSaved,
}: {
  target: Model | 'new' | null
  providerId?: number
  onClose: () => void
  onSaved: () => void
}) {
  const editing = target && target !== 'new' ? target : null
  const { register, handleSubmit, formState: { errors } } = useForm<Values>({
    resolver: zodResolver(schema),
    values: {
      name: editing?.name ?? '',
      modelId: editing?.modelId ?? '',
      contextLength: editing?.contextLength ? String(editing.contextLength) : '',
      capabilities: editing?.capabilities.join(', ') ?? '',
    },
  })
  const save = useMutation({
    mutationFn: (v: Values) => {
      const body = {
        name: v.name,
        contextLength: v.contextLength ? Number(v.contextLength) : 0,
        capabilities: v.capabilities.split(/[,，]/).map((s) => s.trim()).filter(Boolean),
      }
      return editing
        ? modelApi.update(editing.id, body)
        : modelApi.create({ ...body, providerId: providerId!, modelId: v.modelId })
    },
    onSuccess: () => { toast.success('已保存'); onSaved(); onClose() },
  })
  return (
    <Dialog open={!!target} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader><DialogTitle>{editing ? '编辑模型' : '注册模型'}</DialogTitle></DialogHeader>
        <form id='model-form' onSubmit={handleSubmit((v) => save.mutate(v))} className='space-y-4'>
          <Field label='展示名' required error={errors.name?.message}>
            <Input placeholder='如 DeepSeek Chat' {...register('name')} />
          </Field>
          <Field label='上游模型标识' required error={errors.modelId?.message} hint={editing ? '创建后不可修改' : '传给上游的 model 字段'}>
            <Input disabled={!!editing} placeholder='如 deepseek-chat' {...register('modelId')} />
          </Field>
          <Field label='上下文长度' error={errors.contextLength?.message}>
            <Input inputMode='numeric' placeholder='如 65536' {...register('contextLength')} />
          </Field>
          <Field label='能力标签' hint='逗号分隔，如 chat, json, vision'>
            <Input {...register('capabilities')} />
          </Field>
        </form>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button type='submit' form='model-form' disabled={save.isPending || (!editing && !providerId)}>保存</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
