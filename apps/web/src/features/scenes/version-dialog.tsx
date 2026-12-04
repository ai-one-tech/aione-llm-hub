import { useMemo, useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Plus, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { sceneApi } from '@/api/client'
import type { PromptMessage, SceneTaskType, SceneVersion, VariableDef } from '@/api/types'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogBody, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import { Field } from '@/components/form-field'
import { ModelSelect } from '@/components/model-select'
import { ParamsEditor, rowsToParams, toRows, type ParamRow } from './params-editor'

const NONE = '__none__'
/** 新建版本时内置的全部常用调用参数（Anthropic 通道仅识别 temperature / top_p / max_tokens / stop，其余自动忽略）。 */
const DEFAULT_PARAMS = {
  temperature: 0,
  top_p: 0.8,
  max_tokens: 8192,
  frequency_penalty: 0,
  presence_penalty: 0,
  stop: [],
}
const VAR_RE = /\{\{\s*([A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)*)\s*\}\}/g

type VarRow = { name: string; required: boolean; default: string; description: string }

/** 提取模板中使用的变量名（与后端一致的 {{var}} 规则）。 */
function extractVars(msgs: PromptMessage[]): string[] {
  const set = new Set<string>()
  for (const m of msgs) for (const g of m.content.matchAll(VAR_RE)) set.add(g[1])
  return [...set]
}

/** create=全新；derive=基于某版本新建；view=只读查看；edit=基于某版本修改并保存为新版本（内容无变化时后端拒绝）。 */
export type VersionDialogState =
  | { mode: 'create' }
  | { mode: 'derive' | 'view' | 'edit'; base: SceneVersion }

const titleOf = (s: VersionDialogState) => {
  switch (s.mode) {
    case 'create': return '新建版本'
    case 'derive': return `基于 v${s.base.versionNo} 新建版本`
    case 'view': return `查看 v${s.base.versionNo}`
    case 'edit': return `修改 v${s.base.versionNo}`
  }
}

/** 外壳：关闭时不挂载表单，每次打开都得到全新的初始状态。 */
export function VersionDialog({
  sceneId, taskType, latestVersionId, state, onClose, onSaved,
}: {
  sceneId: number
  taskType: SceneTaskType
  latestVersionId?: number
  state: VersionDialogState | null
  onClose: () => void
  onSaved: () => void
}) {
  return (
    <Dialog open={!!state} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className={taskType === 'embedding' ? 'sm:max-w-2xl' : 'h-[90dvh] sm:max-w-6xl'}>
        <DialogHeader>
          <DialogTitle>{state ? titleOf(state) : ''}</DialogTitle>
        </DialogHeader>
        {state && <VersionForm sceneId={sceneId} taskType={taskType} latestVersionId={latestVersionId} state={state} onClose={onClose} onSaved={onSaved} />}
      </DialogContent>
    </Dialog>
  )
}

function VersionForm({
  sceneId, taskType, latestVersionId, state, onClose, onSaved,
}: {
  sceneId: number
  taskType: SceneTaskType
  latestVersionId?: number
  state: VersionDialogState
  onClose: () => void
  onSaved: () => void
}) {
  const base = state.mode === 'create' ? null : state.base
  /** 嵌入场景：仅模型 / 降级 / 超时 / 重试 / 备注，请求体由调用方透传，没有提示词模板、变量与调用参数。 */
  const embedding = taskType === 'embedding'
  const readOnly = state.mode === 'view'
  const editing = state.mode === 'edit'

  const [messages, setMessages] = useState<PromptMessage[]>(
    base?.promptTemplate ?? [{ role: 'system', content: '' }, { role: 'user', content: '{{input}}' }]
  )
  const [vars, setVars] = useState<VarRow[]>(
    (base?.variableDefs ?? [{ name: 'input', required: true }]).map((d: VariableDef) => ({
      name: d.name, required: !!d.required, default: d.default ?? '', description: d.description ?? '',
    }))
  )
  const [paramRows, setParamRows] = useState<ParamRow[]>(toRows((base?.params as Record<string, unknown> | undefined) ?? DEFAULT_PARAMS))
  const [modelId, setModelId] = useState<string>(base ? String(base.modelId) : '')
  const [fallbackId, setFallbackId] = useState<string>(base?.fallbackModelId ? String(base.fallbackModelId) : NONE)
  const [timeoutMs, setTimeoutMs] = useState(String(base?.timeoutMs ?? 600000))
  const [retryTimes, setRetryTimes] = useState(String(base?.retryTimes ?? 3))
  const [remark, setRemark] = useState(editing ? (base?.remark ?? '') : state.mode === 'view' ? (base?.remark ?? '') : '')
  const [error, setError] = useState('')

  const used = useMemo(() => extractVars(messages), [messages])
  const declared = new Set(vars.map((v) => v.name))
  const undeclared = used.filter((u) => !declared.has(u))

  const save = useMutation({
    mutationFn: () => {
      const params = rowsToParams(paramRows)
      if (!modelId) throw new Error('请选择主模型')
      const body = {
        ...(embedding ? {} : {
          promptTemplate: messages,
          variableDefs: vars.map((v) => ({
            name: v.name, required: v.required,
            ...(v.default !== '' ? { default: v.default } : {}),
            ...(v.description ? { description: v.description } : {}),
          })),
          params,
        }),
        modelId: Number(modelId),
        fallbackModelId: fallbackId === NONE ? null : Number(fallbackId),
        timeoutMs: Number(timeoutMs) || 600000,
        retryTimes: Number(retryTimes) || 0,
        remark,
        expectedLatestVersionId: latestVersionId,
      }
      return editing && base ? sceneApi.updateVersion(sceneId, base.id, body) : sceneApi.createVersion(sceneId, body)
    },
    onSuccess: (v) => { toast.success(editing ? `已保存 v${v.versionNo}` : `已生成版本 v${v.versionNo}`); onSaved(); onClose() },
    onError: (e) => { if (e instanceof Error && !('response' in e)) setError(e.message) },
  })

  const setMsg = (i: number, patch: Partial<PromptMessage>) =>
    setMessages((ms) => ms.map((m, idx) => (idx === i ? { ...m, ...patch } : m)))
  const setVar = (i: number, patch: Partial<VarRow>) =>
    setVars((vs) => vs.map((v, idx) => (idx === i ? { ...v, ...patch } : v)))

  return (
    <>
        <DialogBody className={embedding ? 'space-y-5' : 'grid items-start gap-6 lg:grid-cols-2'}>
        <fieldset disabled={readOnly} className='contents'>
          {!embedding && <div className='min-w-0 space-y-5'>
          <section className='space-y-2'>
            <div className='flex items-center justify-between'>
              <h4 className='text-sm font-medium'>提示词模板</h4>
              <Button size='sm' variant='outline' onClick={() => setMessages((m) => [...m, { role: 'user', content: '' }])}><Plus />添加消息</Button>
            </div>
            {messages.map((m, i) => (
              <div key={i} className='flex gap-2'>
                <Select value={m.role} onValueChange={(v) => setMsg(i, { role: v })}>
                  <SelectTrigger className='w-28 shrink-0'><SelectValue /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value='system'>system</SelectItem>
                    <SelectItem value='user'>user</SelectItem>
                    <SelectItem value='assistant'>assistant</SelectItem>
                  </SelectContent>
                </Select>
                <Textarea rows={3} className='font-mono text-sm' placeholder='使用 {{变量名}} 引用变量' value={m.content} onChange={(e) => setMsg(i, { content: e.target.value })} />
                <Button size='icon' variant='ghost' aria-label='删除消息' disabled={messages.length <= 1} onClick={() => setMessages((ms) => ms.filter((_, idx) => idx !== i))}><Trash2 className='size-4' /></Button>
              </div>
            ))}
          </section>

          <section className='space-y-2'>
            <div className='flex items-center justify-between'>
              <h4 className='text-sm font-medium'>变量定义</h4>
              <Button size='sm' variant='outline' onClick={() => setVars((v) => [...v, { name: '', required: true, default: '', description: '' }])}><Plus />添加变量</Button>
            </div>
            {undeclared.length > 0 && (
              <div className='flex flex-wrap items-center gap-2 rounded border border-amber-500/60 bg-amber-500/5 p-2 text-sm'>
                模板使用了未声明的变量：
                {undeclared.map((u) => (
                  <Badge key={u} variant='outline' className='cursor-pointer' onClick={() => setVars((v) => [...v, { name: u, required: true, default: '', description: '' }])}>
                    {u}（点击声明）
                  </Badge>
                ))}
                <Button
                  size='sm' variant='outline' className='ml-auto h-6 px-2 text-xs'
                  onClick={() => setVars((v) => [...v, ...undeclared.map((u) => ({ name: u, required: true, default: '', description: '' }))])}
                >
                  一键声明全部
                </Button>
              </div>
            )}
            {vars.map((v, i) => (
              <div key={i} className='grid grid-cols-[1fr_auto_1fr_auto] items-center gap-2'>
                <Input placeholder='变量名' value={v.name} onChange={(e) => setVar(i, { name: e.target.value })} />
                <label className='flex items-center gap-1 text-sm'>
                  <input type='checkbox' checked={v.required} onChange={(e) => setVar(i, { required: e.target.checked })} />必填
                </label>
                <Input placeholder='默认值' value={v.default} onChange={(e) => setVar(i, { default: e.target.value })} />
                <Button size='icon' variant='ghost' aria-label='删除变量' onClick={() => setVars((vs) => vs.filter((_, idx) => idx !== i))}><Trash2 className='size-4' /></Button>
                <Input className='col-span-3' placeholder='说明' value={v.description} onChange={(e) => setVar(i, { description: e.target.value })} />
              </div>
            ))}
          </section>
          </div>}

          <div className={embedding ? 'min-w-0 space-y-5' : 'min-w-0 space-y-5 lg:border-l lg:pl-6'}>
          <section className='grid gap-4 sm:grid-cols-2'>
            <Field label='主模型' required>
              <ModelSelect value={modelId} onChange={setModelId} emptyLabel='选择模型' allowEmpty={false} />
            </Field>
            <Field label='降级模型' hint={embedding ? '主模型调用失败时切换' : '主模型在首字节前失败时切换'}>
              <ModelSelect
                value={fallbackId === NONE ? '' : fallbackId}
                onChange={(v) => setFallbackId(v || NONE)}
                emptyLabel='不降级'
                exclude={modelId ? [modelId] : undefined}
              />
            </Field>
            <Field label='超时（ms）' hint={embedding ? '单次请求的整体超时' : '非流式为整体超时；流式为相邻数据块的空闲超时'}>
              <Input inputMode='numeric' value={timeoutMs} onChange={(e) => setTimeoutMs(e.target.value)} />
            </Field>
            <Field label='重试次数' hint={embedding ? '0~5，仅在可重试错误（网络错误、429、5xx）时生效' : '0~5，仅在首字节前、可重试错误时生效'}>
              <Input inputMode='numeric' value={retryTimes} onChange={(e) => setRetryTimes(e.target.value)} />
            </Field>
          </section>

          {!embedding && (
            <ParamsEditor
              rows={paramRows}
              onChange={setParamRows}
              description='调用方传入的同名参数会被忽略；值留空的行不会保存；未配置的参数回落到模型的默认参数'
            />
          )}
          <Field label='版本备注'>
            <Input placeholder='如：升级到新模型 / 调整措辞' value={remark} onChange={(e) => setRemark(e.target.value)} />
          </Field>
          {error && <p className='text-sm text-destructive'>{error}</p>}
          </div>
        </fieldset>
        </DialogBody>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>{readOnly ? '关闭' : '取消'}</Button>
          {!readOnly && (
            <Button disabled={save.isPending} onClick={() => { setError(''); save.mutate() }}>
              {editing ? '保存修改' : '保存为新版本'}
            </Button>
          )}
        </DialogFooter>
    </>
  )
}
