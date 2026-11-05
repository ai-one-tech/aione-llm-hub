import { useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { Plus, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { evalDatasetApi, evalTaskApi, sceneApi } from '@/api/client'
import type { EvalCandidateInput, EvalEstimate, EvalRule, EvalTask, EvalTaskInput } from '@/api/types'
import { useWorkspaceId } from '@/hooks/use-workspace'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { Field } from '@/components/form-field'
import { ModelSelect } from '@/components/model-select'
import { PageShell } from '@/components/page-shell'
import { WorkspaceGate } from '@/components/workspace-gate'

const MAX_CANDIDATES = 3
const sel = 'h-9 w-full rounded-md border bg-background px-3 text-sm text-foreground dark:scheme-dark'

type CandForm = { name: string; versionId: string; modelId: string; promptJson: string; paramsJson: string }
const emptyCand = (): CandForm => ({ name: '', versionId: '', modelId: '', promptJson: '', paramsJson: '' })

const RULES: { type: string; label: string }[] = [
  { type: 'json_valid', label: '输出为合法 JSON' },
  { type: 'required_fields', label: '包含必需字段' },
  { type: 'regex', label: '匹配正则' },
  { type: 'equals_expected', label: '与期望输出一致' },
  { type: 'contains_expected', label: '包含期望输出' },
]

const DEFAULT_JUDGE_PROMPT = `你是严格的评审员。请根据【输入】评估【输出】的质量（准确性、完整性、格式规范性），如有【期望输出】请以其为参照。
只返回一个 JSON 对象：{"score": 0 到 100 的数字, "reason": "一句话理由"}，不要输出其他内容。

【输入】
{{input}}

【输出】
{{output}}

【期望输出】
{{expected}}`

export function EvalTaskCreate({ datasetId }: { datasetId?: number }) {
  const ws = useWorkspaceId()
  const nav = useNavigate()
  const datasets = useQuery({ queryKey: ['eval-datasets', ws], queryFn: () => evalDatasetApi.list(), enabled: ws != null })

  const [name, setName] = useState('')
  const [dsId, setDsId] = useState(datasetId ? String(datasetId) : '')
  const dataset = datasets.data?.find((d) => String(d.id) === dsId)
  const scene = useQuery({ queryKey: ['scene', ws, dataset?.sceneId], queryFn: () => sceneApi.get(dataset!.sceneId), enabled: !!dataset })
  const versions = useQuery({ queryKey: ['scene-versions', ws, dataset?.sceneId], queryFn: () => sceneApi.versions(dataset!.sceneId), enabled: !!dataset })

  const [baselineId, setBaselineId] = useState('')
  const [cands, setCands] = useState<CandForm[]>([emptyCand()])
  const [ruleOn, setRuleOn] = useState<Record<string, boolean>>({})
  const [fields, setFields] = useState('')
  const [pattern, setPattern] = useState('')
  const [judgeOn, setJudgeOn] = useState(false)
  const [judgeModel, setJudgeModel] = useState('')
  const [judgePrompt, setJudgePrompt] = useState(DEFAULT_JUDGE_PROMPT)
  const [judgeWeight, setJudgeWeight] = useState('0.5')
  const [ruleWeight, setRuleWeight] = useState('0.5')
  const [passScore, setPassScore] = useState('60')
  const [concurrency, setConcurrency] = useState('4')
  const [estimate, setEstimate] = useState<EvalEstimate | null>(null)

  const [errors, setErrors] = useState<Record<string, string>>({})
  const clr = (...keys: string[]) => setErrors((e) => (keys.some((k) => k in e) ? Object.fromEntries(Object.entries(e).filter(([k]) => !keys.includes(k))) : e))
  const setCand = (i: number, p: Partial<CandForm>) => { setCands(cands.map((c, j) => (j === i ? { ...c, ...p } : c))); setEstimate(null); clr(`c${i}`, `c${i}.prompt`, `c${i}.params`) }
  const activeVersion = versions.data?.find((v) => v.id === scene.data?.activeVersionId)

  // 校验表单，返回 字段→错误文案
  const validate = (): Record<string, string> => {
    const e: Record<string, string> = {}
    if (!name.trim()) e.name = '请输入任务名称'
    if (!dsId) e.dsId = '请选择评测集'
    cands.forEach((c, i) => {
      let bad = false
      for (const [k, v, label] of [['prompt', c.promptJson, '提示词'], ['params', c.paramsJson, '调用参数']] as const) {
        if (!v.trim()) continue
        try { JSON.parse(v) } catch { e[`c${i}.${k}`] = `${label}不是合法 JSON`; bad = true }
      }
      if (!bad && !c.versionId && !c.modelId && !c.promptJson.trim() && !c.paramsJson.trim()) e[`c${i}`] = '请选择「基于已有版本」，或至少覆盖模型/提示词/调用参数中的一项'
    })
    if (ruleOn.required_fields && !fields.split(/[,，]/).some((s) => s.trim())) e.fields = '请填写至少一个必需字段'
    if (ruleOn.regex) {
      if (!pattern) e.pattern = '请填写正则'
      else try { new RegExp(pattern) } catch { e.pattern = '正则不合法' }
    }
    if (judgeOn && !judgeModel) e.judgeModel = '请选择评审模型'
    return e
  }

  // 表单 → 请求体（调用前需已通过 validate）
  const build = (): EvalTaskInput => {
    const candidates: EvalCandidateInput[] = cands.map((c) => {
      const o: NonNullable<EvalCandidateInput['override']> = {}
      if (c.modelId) o.modelId = Number(c.modelId)
      if (c.promptJson.trim()) o.promptTemplate = JSON.parse(c.promptJson)
      if (c.paramsJson.trim()) o.params = JSON.parse(c.paramsJson)
      const hasOverride = Object.keys(o).length > 0
      return { name: c.name || undefined, versionId: c.versionId ? Number(c.versionId) : undefined, override: hasOverride ? o : undefined }
    })
    const rules: EvalRule[] = RULES.filter((r) => ruleOn[r.type]).map((r) => ({
      type: r.type,
      fields: r.type === 'required_fields' ? fields.split(/[,，]/).map((s) => s.trim()).filter(Boolean) : undefined,
      pattern: r.type === 'regex' ? pattern : undefined,
    }))
    return {
      name: name.trim(), datasetId: Number(dsId), baselineVersionId: baselineId ? Number(baselineId) : undefined, candidates,
      concurrency: Number(concurrency) || undefined, passScore: Number(passScore) || undefined,
      rules: rules.length ? rules : undefined,
      ruleWeight: judgeOn && rules.length ? Number(ruleWeight) : undefined,
      judge: judgeOn ? { model_id: Number(judgeModel), prompt: judgePrompt, weight: Number(judgeWeight) } : undefined,
    }
  }
  // 校验在 mutation 之外完成：失败只提示一次，不会触发全局「操作失败」
  const submit = (run: (b: EvalTaskInput) => void) => {
    const e = validate()
    setErrors(e)
    const n = Object.keys(e).length
    if (n > 0) {
      toast.error(`有 ${n} 项未通过校验，请按红色提示修改`)
      setTimeout(() => document.querySelector('[data-field-error]')?.scrollIntoView({ behavior: 'smooth', block: 'center' }))
      return
    }
    run(build())
  }
  const doEstimate = useMutation({ mutationFn: evalTaskApi.estimate, onSuccess: setEstimate, onError: () => {} })
  const doCreate = useMutation({
    mutationFn: evalTaskApi.create,
    onSuccess: (t: EvalTask) => { toast.success('任务已创建，请在详情页启动'); nav({ to: '/eval-tasks/$taskId', params: { taskId: String(t.id) } }) },
    onError: () => {},
  })

  return (
    <PageShell
      backTo='/eval-tasks'
      title='新建评测任务'
      description='选择评测集，配置基线与候选方案和评分策略；创建前可预估调用量。'
    >
      <WorkspaceGate>
        <div className='mx-auto max-w-4xl space-y-4'>
          <Card>
            <CardHeader><CardTitle className='text-base'>1. 评测集</CardTitle></CardHeader>
            <CardContent className='grid gap-4 sm:grid-cols-2'>
              <Field label='任务名称' required error={errors.name}><Input value={name} onChange={(e) => { setName(e.target.value); clr('name') }} /></Field>
              <Field label='评测集' required error={errors.dsId} hint={dataset ? `场景：${dataset.sceneCode}，共 ${dataset.itemCount} 条` : undefined}>
                <select className={sel} value={dsId} onChange={(e) => { setDsId(e.target.value); setBaselineId(''); setEstimate(null); clr('dsId') }}>
                  <option value=''>请选择</option>
                  {datasets.data?.map((d) => <option key={d.id} value={d.id}>{d.name}（{d.itemCount} 条）</option>)}
                </select>
              </Field>
            </CardContent>
          </Card>

          <Card>
            <CardHeader><CardTitle className='text-base'>2. 基线</CardTitle></CardHeader>
            <CardContent>
              <Field label='基线版本' hint={activeVersion ? `留空则使用当前生效版本 v${activeVersion.versionNo}` : '该场景暂无生效版本，请显式指定基线版本'}>
                <select className={sel} value={baselineId} onChange={(e) => { setBaselineId(e.target.value); setEstimate(null) }}>
                  <option value=''>当前生效版本</option>
                  {versions.data?.map((v) => <option key={v.id} value={v.id}>v{v.versionNo}{v.remark ? ` · ${v.remark}` : ''}</option>)}
                </select>
              </Field>
            </CardContent>
          </Card>

          <Card>
            <CardHeader className='flex-row items-center justify-between'>
              <CardTitle className='text-base'>3. 候选方案（最多 {MAX_CANDIDATES} 个）</CardTitle>
              <Button size='sm' variant='outline' disabled={cands.length >= MAX_CANDIDATES} onClick={() => setCands([...cands, emptyCand()])}><Plus />添加候选</Button>
            </CardHeader>
            <CardContent className='space-y-4'>
              {cands.map((c, i) => (
                <div key={i} className='space-y-3 rounded-md border p-3'>
                  <div className='flex items-center justify-between'>
                    <span className='text-sm font-medium'>候选 {i + 1}</span>
                    {cands.length > 1 && <Button size='icon' variant='ghost' onClick={() => { setCands(cands.filter((_, j) => j !== i)); setEstimate(null) }}><Trash2 className='size-4' /></Button>}
                  </div>
                  <div className='grid gap-3 sm:grid-cols-3'>
                    <Field label='名称'><Input value={c.name} placeholder={`候选 ${i + 1}`} onChange={(e) => setCand(i, { name: e.target.value })} /></Field>
                    <Field label='基于已有版本' hint='留空则基于基线' error={errors[`c${i}`]}>
                      <select className={sel} value={c.versionId} onChange={(e) => setCand(i, { versionId: e.target.value })}>
                        <option value=''>基线配置</option>
                        {versions.data?.map((v) => <option key={v.id} value={v.id}>v{v.versionNo}</option>)}
                      </select>
                    </Field>
                    <Field label='覆盖模型' hint='留空则不改'>
                      <ModelSelect value={c.modelId} onChange={(v) => setCand(i, { modelId: v })} emptyLabel='不覆盖' />
                    </Field>
                  </div>
                  <div className='grid gap-3 sm:grid-cols-2'>
                    <Field label='覆盖提示词（JSON，可选）' error={errors[`c${i}.prompt`]} hint='如 [{"role":"user","content":"…{{text}}"}]'>
                      <Textarea rows={4} className='font-mono text-xs' value={c.promptJson} onChange={(e) => setCand(i, { promptJson: e.target.value })} />
                    </Field>
                    <Field label='覆盖调用参数（JSON，可选）' error={errors[`c${i}.params`]} hint='如 {"temperature":0.2}，整体替换'>
                      <Textarea rows={4} className='font-mono text-xs' value={c.paramsJson} onChange={(e) => setCand(i, { paramsJson: e.target.value })} />
                    </Field>
                  </div>
                </div>
              ))}
            </CardContent>
          </Card>

          <Card>
            <CardHeader><CardTitle className='text-base'>4. 评分策略</CardTitle></CardHeader>
            <CardContent className='space-y-4'>
              <div className='space-y-2'>
                <div className='text-sm font-medium'>规则校验</div>
                <div className='grid gap-2 sm:grid-cols-2'>
                  {RULES.map((r) => (
                    <label key={r.type} className='flex items-center gap-2 text-sm'>
                      <Checkbox checked={!!ruleOn[r.type]} onCheckedChange={(v) => { setRuleOn({ ...ruleOn, [r.type]: v === true }); setEstimate(null) }} />{r.label}
                    </label>
                  ))}
                </div>
                {ruleOn.required_fields && <Field label='必需字段' hint='逗号分隔' error={errors.fields}><Input value={fields} onChange={(e) => { setFields(e.target.value); clr('fields') }} /></Field>}
                {ruleOn.regex && <Field label='正则' error={errors.pattern}><Input className='font-mono' value={pattern} onChange={(e) => { setPattern(e.target.value); clr('pattern') }} /></Field>}
              </div>
              <div className='space-y-3'>
                <label className='flex items-center gap-2 text-sm font-medium'>
                  <Checkbox checked={judgeOn} onCheckedChange={(v) => { setJudgeOn(v === true); setEstimate(null) }} />LLM 评审
                </label>
                {judgeOn && (
                  <div className='space-y-3 rounded-md border p-3'>
                    <div className='grid gap-3 sm:grid-cols-3'>
                      <Field label='评审模型' required error={errors.judgeModel} hint='须与被测配置所用模型不同'>
                        <ModelSelect value={judgeModel} onChange={(v) => { setJudgeModel(v); setEstimate(null); clr('judgeModel') }} emptyLabel='请选择' />
                      </Field>
                      <Field label='评审权重'><Input type='number' step='0.1' min={0} value={judgeWeight} onChange={(e) => setJudgeWeight(e.target.value)} /></Field>
                      <Field label='规则权重' hint='与规则校验组合时生效'><Input type='number' step='0.1' min={0} value={ruleWeight} onChange={(e) => setRuleWeight(e.target.value)} /></Field>
                    </div>
                    <Field label='评审提示词' hint='占位符：{{input}} {{output}} {{expected}}；需让模型返回 {"score":0-100,"reason":"…"}'>
                      <Textarea rows={8} className='font-mono text-xs' value={judgePrompt} onChange={(e) => setJudgePrompt(e.target.value)} />
                    </Field>
                  </div>
                )}
              </div>
              <div className='grid gap-3 sm:grid-cols-2'>
                <Field label='通过分数线' hint='最终分 ≥ 该值计为通过（0~100）'><Input type='number' min={0} max={100} value={passScore} onChange={(e) => setPassScore(e.target.value)} /></Field>
                <Field label='并发数' hint='超过服务端上限时按上限收敛'><Input type='number' min={1} value={concurrency} onChange={(e) => { setConcurrency(e.target.value); setEstimate(null) }} /></Field>
              </div>
            </CardContent>
          </Card>

          {estimate && (
            <Card>
              <CardHeader><CardTitle className='text-base'>调用量预估</CardTitle></CardHeader>
              <CardContent className='grid gap-2 text-sm sm:grid-cols-3'>
                <div>样本数：<b>{estimate.items}</b></div>
                <div>配置数（基线+候选）：<b>{estimate.configs}</b></div>
                <div>实际并发：<b>{estimate.concurrency}</b></div>
                <div>基线调用：<b>{estimate.baselineMin}~{estimate.baselineMax}</b>（可复用来源日志）</div>
                <div>候选调用：<b>{estimate.candidateCalls}</b></div>
                <div>评审调用：<b>{estimate.judgeCalls}</b></div>
                <div className='sm:col-span-3'>合计：<b>{estimate.totalMin}~{estimate.totalMax}</b> 次上游调用，将真实消耗 token。</div>
              </CardContent>
            </Card>
          )}

          <div className='flex justify-end gap-2'>
            <Button variant='outline' disabled={doEstimate.isPending} onClick={() => submit(doEstimate.mutate)}>预估调用量</Button>
            <Button disabled={doCreate.isPending} onClick={() => submit(doCreate.mutate)}>创建任务</Button>
          </div>
        </div>
      </WorkspaceGate>
    </PageShell>
  )
}
