import { Plus, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ParamNameSelect } from './param-name-select'

/** 参数名 → 固定描述（前端映射，不入库）。 */
export const PARAM_DESC: Record<string, string> = {
  temperature: '采样温度，0~2；越高越发散，越低越稳定',
  top_p: '核采样概率，0~1；与 temperature 二选一调整即可',
  max_tokens: '单次回复最大生成 token 数',
  frequency_penalty: '频率惩罚，-2~2；正值降低重复用词（Anthropic 忽略）',
  presence_penalty: '存在惩罚，-2~2；正值鼓励引入新话题（Anthropic 忽略）',
  stop: '停止序列，JSON 数组，如 ["END"]',
  seed: '随机种子，固定后尽量得到可复现结果',
  top_k: '仅从概率最高的 K 个 token 中采样（部分模型支持）',
  reasoning_effort: '推理强度（OpenAI o/gpt-5 系列）：minimal / low / medium / high，新模型另有 none / xhigh',
  enable_thinking: '是否开启思考（Qwen 等，布尔）：true / false',
  thinking_budget: '思考最大 token 数（Qwen，需 enable_thinking=true）',
  thinking: '思考配置，JSON 对象。Anthropic：{"type":"enabled","budget_tokens":2048}；GLM / Kimi / DeepSeek V3.1：{"type":"disabled"}',
  verbosity: '输出详略（OpenAI gpt-5 系列）：low / medium / high',
}

export type ParamRow = { name: string; value: string }

export const toRows = (params: Record<string, unknown>): ParamRow[] =>
  Object.entries(params).map(([name, v]) => ({ name, value: typeof v === 'string' ? v : JSON.stringify(v) }))

/** 值按 JSON 解析（数字/布尔/数组），失败则当作字符串。 */
function parseValue(raw: string): unknown {
  try { return JSON.parse(raw) } catch { return raw }
}

/** 把编辑行转成参数对象：忽略名称或值为空的行，名称重复时抛错。 */
export function rowsToParams(rows: ParamRow[]): Record<string, unknown> {
  const params: Record<string, unknown> = {}
  for (const r of rows) {
    const name = r.name.trim()
    if (!name || r.value.trim() === '') continue
    if (name in params) throw new Error(`调用参数「${name}」重复`)
    params[name] = parseValue(r.value.trim())
  }
  return params
}

/** 调用参数编辑器：场景版本与模型默认参数共用。 */
export function ParamsEditor({
  rows, onChange, description, title = '调用参数',
}: {
  rows: ParamRow[]
  onChange: (rows: ParamRow[]) => void
  description: string
  title?: string
}) {
  const set = (i: number, patch: Partial<ParamRow>) => onChange(rows.map((r, idx) => (idx === i ? { ...r, ...patch } : r)))
  return (
    <section className='space-y-2'>
      <div className='flex items-center justify-between gap-3'>
        <div>
          <h4 className='text-sm font-medium'>{title}</h4>
          <p className='text-xs text-muted-foreground'>{description}</p>
        </div>
        <Button type='button' size='sm' variant='outline' className='shrink-0' onClick={() => onChange([...rows, { name: '', value: '' }])}><Plus />添加参数</Button>
      </div>
      {rows.length > 0 && (
        <div className='grid grid-cols-[1fr_1fr_auto] items-center gap-2 text-xs text-muted-foreground'>
          <span>名称</span><span>值</span><span className='w-9' />
        </div>
      )}
      {rows.map((r, i) => (
        <div key={i} className='grid grid-cols-[1fr_1fr_auto] items-center gap-x-2 gap-y-1'>
          <ParamNameSelect value={r.name} onChange={(name) => set(i, { name })} options={PARAM_DESC} />
          <Input className='font-mono text-sm' placeholder='值' value={r.value} onChange={(e) => set(i, { value: e.target.value })} />
          <Button type='button' size='icon' variant='ghost' aria-label='删除参数' onClick={() => onChange(rows.filter((_, idx) => idx !== i))}><Trash2 className='size-4' /></Button>
          <span className='col-span-2 text-xs text-muted-foreground'>{PARAM_DESC[r.name.trim()] ?? '自定义参数'}</span>
        </div>
      ))}
    </section>
  )
}
