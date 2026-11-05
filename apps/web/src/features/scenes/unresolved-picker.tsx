import { useQuery } from '@tanstack/react-query'
import { modelApi, providerApi, type SceneModelRef } from '@/api/client'
import { refKey } from './ref-key'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'

const PROVIDER_TYPE_LABEL: Record<string, string> = { openai_compatible: 'OpenAI 兼容', anthropic: 'Anthropic' }

// 为当前工作空间找不到的模型选择已有模型替代。
export function UnresolvedPicker({ items, picked, onPick }: {
  items: SceneModelRef[]
  picked: Record<string, number>
  onPick: (key: string, modelId: number) => void
}) {
  const providers = useQuery({ queryKey: ['providers-for-scene-import'], queryFn: providerApi.list })
  const models = useQuery({ queryKey: ['models-for-scene-import'], queryFn: () => modelApi.list() })
  const providerName = (id: number) => providers.data?.find((p) => p.id === id)?.name ?? id
  return (
    <div className='max-h-72 space-y-3 overflow-y-auto'>
      {items.map((r) => (
        <div key={refKey(r)} className='space-y-1.5 rounded-md border p-3'>
          <div className='text-sm'>
            <span className='font-mono'>{r.modelId}</span>
            <span className='text-muted-foreground'> · {PROVIDER_TYPE_LABEL[r.type] ?? r.type} · {r.baseUrl}</span>
          </div>
          <Select value={picked[refKey(r)] ? String(picked[refKey(r)]) : ''} onValueChange={(v) => onPick(refKey(r), Number(v))}>
            <SelectTrigger className='w-full'><SelectValue placeholder='选择已有模型替代' /></SelectTrigger>
            <SelectContent>
              {models.data?.map((m) => (
                <SelectItem key={m.id} value={String(m.id)}>
                  {providerName(m.providerId)} / {m.name}（{m.modelId}）
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      ))}
    </div>
  )
}
