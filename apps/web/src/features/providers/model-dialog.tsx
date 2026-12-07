import { z } from 'zod'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { toast } from 'sonner'
import { modelApi } from '@/api/client'
import type { Model } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Dialog, DialogBody, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/form-field'
import { parsePrice } from '@/lib/format'
import { ParamsEditor, rowsToParams, toRows, type ParamRow } from '@/features/scenes/params-editor'

const PRICE_RE = /^\d*(\.\d{0,4})?$/ // 非负，最多 4 位小数
const PRICE_MSG = '需为非负数，最多 4 位小数'
const MAX_PRICE = 1_000_000
const priceStr = (v?: number | null) => (v == null ? '' : String(v))

const schema = z.object({
  name: z.string().trim().min(1, '请输入名称'),
  modelId: z.string().trim().min(1, '请输入上游模型标识'),
  contextLength: z.string().regex(/^\d*$/, '需为非负整数'),
  capabilities: z.string(),
  priceInput: z.string().regex(PRICE_RE, PRICE_MSG),
  priceOutput: z.string().regex(PRICE_RE, PRICE_MSG),
  priceCacheHit: z.string().regex(PRICE_RE, PRICE_MSG),
  priceCacheWrite: z.string().regex(PRICE_RE, PRICE_MSG),
})
type Values = z.infer<typeof schema>

/** 单价输入：左侧 ¥，右侧单位「元 / 百万 token」 */
function PriceInput(props: React.ComponentProps<typeof Input>) {
  return (
    <div className='relative'>
      <span className='pointer-events-none absolute inset-y-0 start-3 flex items-center text-sm text-muted-foreground'>¥</span>
      <Input inputMode='decimal' className='ps-7 pe-24' {...props} />
      <span className='pointer-events-none absolute inset-y-0 end-3 flex items-center text-xs text-muted-foreground'>元 / 百万 token</span>
    </div>
  )
}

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
      priceInput: editing ? priceStr(editing.pricing.input) : '',
      priceOutput: editing ? priceStr(editing.pricing.output) : '',
      priceCacheHit: priceStr(editing?.pricing.cacheHit),
      priceCacheWrite: priceStr(editing?.pricing.cacheWrite),
    },
  })
  const [paramRows, setParamRows] = useState<ParamRow[]>(toRows(editing?.defaultParams ?? {}))
  const [error, setError] = useState('')
  const save = useMutation({
    mutationFn: (v: Values) => {
      setError('')
      const pricing = {
        input: parsePrice(v.priceInput) ?? 0,
        output: parsePrice(v.priceOutput) ?? 0,
        cacheHit: parsePrice(v.priceCacheHit),
        cacheWrite: parsePrice(v.priceCacheWrite),
      }
      if ([pricing.input, pricing.output, pricing.cacheHit ?? 0, pricing.cacheWrite ?? 0].some((p) => p > MAX_PRICE)) {
        throw new Error(`单价不能超过 ${MAX_PRICE.toLocaleString()} 元 / 百万 token`)
      }
      const body = {
        pricing,
        name: v.name,
        contextLength: v.contextLength ? Number(v.contextLength) : 0,
        capabilities: v.capabilities.split(/[,，]/).map((s) => s.trim()).filter(Boolean),
        defaultParams: rowsToParams(paramRows),
      }
      return editing
        ? modelApi.update(editing.id, body)
        : modelApi.create({ ...body, providerId: providerId!, modelId: v.modelId })
    },
    onSuccess: () => { toast.success('已保存'); onSaved(); onClose() },
    onError: (e) => { if (e instanceof Error && !('response' in e)) setError(e.message) },
  })
  return (
    <Dialog open={!!target} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-xl'>
        <DialogHeader><DialogTitle>{editing ? '编辑模型' : '注册模型'}</DialogTitle></DialogHeader>
        <DialogBody>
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
          <div className='space-y-2'>
            <div>
              <div className='text-sm font-medium'>计费单价</div>
              <p className='text-xs text-muted-foreground'>单位：元 / 百万 token。仅对之后的调用生效，历史日志保留调用当时的单价；输入、输出均为 0 视为未定价（费用记 0）</p>
            </div>
            <div className='grid grid-cols-2 gap-3'>
              <Field label='输入' error={errors.priceInput?.message}>
                <PriceInput placeholder='0' {...register('priceInput')} />
              </Field>
              <Field label='输出' error={errors.priceOutput?.message}>
                <PriceInput placeholder='0' {...register('priceOutput')} />
              </Field>
              <Field label='输入（缓存命中）' error={errors.priceCacheHit?.message}>
                <PriceInput placeholder='留空 = 同输入价' {...register('priceCacheHit')} />
              </Field>
              <Field label='缓存创建' error={errors.priceCacheWrite?.message}>
                <PriceInput placeholder='留空 = 同输入价' {...register('priceCacheWrite')} />
              </Field>
            </div>
          </div>
          <ParamsEditor
            title='默认请求参数'
            rows={paramRows}
            onChange={setParamRows}
            description='对所有引用该模型的场景生效；场景版本里的同名参数优先，值留空的行不会保存'
          />
          {error && <p className='text-sm text-destructive'>{error}</p>}
        </form>
        </DialogBody>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button type='submit' form='model-form' disabled={save.isPending || (!editing && !providerId)}>保存</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
