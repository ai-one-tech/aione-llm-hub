import type { SceneModelRef } from '@/api/client'
import { ModelSelect } from '@/components/model-select'
import { refKey } from './ref-key'

const PROVIDER_TYPE_LABEL: Record<string, string> = { openai_compatible: 'OpenAI 兼容', anthropic: 'Anthropic' }

// 为当前工作空间找不到的模型选择已有模型替代。
export function UnresolvedPicker({ items, picked, onPick }: {
  items: SceneModelRef[]
  picked: Record<string, number>
  onPick: (key: string, modelId: number) => void
}) {
  return (
    <div className='max-h-72 space-y-3 overflow-y-auto'>
      {items.map((r) => (
        <div key={refKey(r)} className='space-y-1.5 rounded-md border p-3'>
          <div className='text-sm'>
            <span className='font-mono'>{r.modelId}</span>
            <span className='text-muted-foreground'> · {PROVIDER_TYPE_LABEL[r.type] ?? r.type} · {r.baseUrl}</span>
          </div>
          <ModelSelect
            value={picked[refKey(r)] ? String(picked[refKey(r)]) : ''}
            onChange={(v) => onPick(refKey(r), Number(v))}
            emptyLabel='选择已有模型替代'
            allowEmpty={false}
          />
        </div>
      ))}
    </div>
  )
}
