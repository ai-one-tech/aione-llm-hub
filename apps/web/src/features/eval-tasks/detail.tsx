import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Pencil } from 'lucide-react'
import { toast } from 'sonner'
import { evalTaskApi } from '@/api/client'
import type { EvalCandidate, EvalCompareRow, EvalConfigReport, EvalResult, EvalTask } from '@/api/types'
import { useWorkspaceId } from '@/hooks/use-workspace'
import { fmtTime } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Field } from '@/components/form-field'
import { PageShell } from '@/components/page-shell'
import { WorkspaceGate } from '@/components/workspace-gate'
import { ProgressBar, TaskStatusBadge } from './status'

const PAGE_SIZE = 10

const pct = (v: number | null) => (v == null ? '-' : `${(v * 100).toFixed(1)}%`)
const num = (v: number | null, d = 1) => (v == null ? '-' : v.toFixed(d))
const sign = (v: number | null, f: (n: number) => string) => (v == null ? null : (v > 0 ? '+' : '') + f(v))

// 差值着色：higherBetter 为 true 时正值为绿
function Diff({ v, fmt, higherBetter }: { v: number | null; fmt: (n: number) => string; higherBetter: boolean }) {
  const t = sign(v, fmt)
  if (t == null) return null
  const good = v === 0 ? null : (v! > 0) === higherBetter
  return <span className={`ms-1 text-xs ${good == null ? 'text-muted-foreground' : good ? 'text-green-600' : 'text-red-600'}`}>{t}</span>
}

function ReportTable({ configs }: { configs: EvalConfigReport[] }) {
  return (
    <div className='overflow-x-auto rounded-md border'>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>配置</TableHead>
            <TableHead className='text-end'>质量分均值</TableHead>
            <TableHead className='text-end'>通过率</TableHead>
            <TableHead className='text-end'>格式合法率</TableHead>
            <TableHead className='text-end'>失败率</TableHead>
            <TableHead className='text-end'>平均 / P95 延迟</TableHead>
            <TableHead className='text-end'>token（入/出）</TableHead>
            <TableHead className='text-end'>评审 token</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {configs.map((c) => (
            <TableRow key={c.candidateId}>
              <TableCell className='font-medium'>
                {c.name}{c.kind === 'baseline' && <Badge variant='outline' className='ms-1.5'>基线</Badge>}
                <div className='text-xs text-muted-foreground'>{c.success}/{c.total} 成功</div>
              </TableCell>
              <TableCell className='text-end tabular-nums'>{num(c.avgScore)}<Diff v={c.diffAvgScore} fmt={(n) => n.toFixed(1)} higherBetter /></TableCell>
              <TableCell className='text-end tabular-nums'>{pct(c.passRate)}<Diff v={c.diffPassRate} fmt={(n) => `${(n * 100).toFixed(1)}%`} higherBetter /></TableCell>
              <TableCell className='text-end tabular-nums'>{pct(c.formatRate)}</TableCell>
              <TableCell className='text-end tabular-nums'>{pct(c.failRate)}<Diff v={c.diffFailRate} fmt={(n) => `${(n * 100).toFixed(1)}%`} higherBetter={false} /></TableCell>
              <TableCell className='text-end tabular-nums'>
                {c.success > 0 ? `${Math.round(c.avgLatencyMs)} / ${Math.round(c.p95LatencyMs)} ms` : '-'}
                <Diff v={c.diffAvgLatencyMs} fmt={(n) => `${Math.round(n)}ms`} higherBetter={false} />
              </TableCell>
              <TableCell className='text-end tabular-nums'>{c.promptTokens} / {c.completionTokens}<Diff v={c.diffTokens} fmt={(n) => String(n)} higherBetter={false} /></TableCell>
              <TableCell className='text-end tabular-nums'>{c.judgeTokens || '-'}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

function ScoreDialog({ taskId, target, onClose, onSaved }: { taskId: number; target: EvalResult | null; onClose: () => void; onSaved: () => void }) {
  const [score, setScore] = useState('')
  const [note, setNote] = useState('')
  const [opened, setOpened] = useState<number | null>(null)
  if (target && target.id !== opened) {
    setOpened(target.id)
    setScore(target.manualScore == null ? '' : String(target.manualScore))
    setNote(target.manualNote)
  }
  const save = useMutation({
    mutationFn: (s: number | null) => evalTaskApi.score(taskId, target!.id, { score: s, note }),
    onSuccess: () => { toast.success('已保存'); onSaved(); onClose() },
  })
  const submit = () => {
    const n = Number(score)
    if (score.trim() === '' || Number.isNaN(n) || n < 0 || n > 100) { toast.error('请输入 0~100 的分数'); return }
    save.mutate(n)
  }
  return (
    <Dialog open={!!target} onOpenChange={(o) => { if (!o) { setOpened(null); onClose() } }}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle>人工评分</DialogTitle>
          <DialogDescription>人工分覆盖自动分（自动分：{num(target?.autoScore ?? null)}），报告以人工分优先。</DialogDescription>
        </DialogHeader>
        <Field label='分数（0~100）'><Input type='number' min={0} max={100} value={score} onChange={(e) => setScore(e.target.value)} /></Field>
        <Field label='备注'><Input value={note} onChange={(e) => setNote(e.target.value)} /></Field>
        <DialogFooter>
          {target?.manualScore != null && <Button variant='outline' disabled={save.isPending} onClick={() => save.mutate(null)}>撤销人工分</Button>}
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button disabled={save.isPending} onClick={submit}>保存</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function ResultCell({ r, onScore }: { r?: EvalResult; onScore: (r: EvalResult) => void }) {
  if (!r) return <span className='text-xs text-muted-foreground'>未回放</span>
  return (
    <div className='space-y-1.5'>
      <div className='flex flex-wrap items-center gap-1.5'>
        {r.status !== 'success'
          ? <Badge variant='destructive'>失败</Badge>
          : <Badge variant='secondary' className='tabular-nums'>{num(r.score)}</Badge>}
        {r.manualScore != null && <Badge variant='outline' title={`${r.manualBy}：${r.manualNote || '无备注'}`}>人工</Badge>}
        {r.reusedLogId && <Badge variant='outline'>复用日志 #{r.reusedLogId}</Badge>}
        {r.formatOk === false && <Badge variant='destructive'>格式不合法</Badge>}
        <span className='text-xs text-muted-foreground tabular-nums'>{r.latencyMs}ms · {r.promptTokens}/{r.completionTokens}</span>
        {r.status === 'success' && (
          <Button size='icon' variant='ghost' className='size-6' title='人工评分' onClick={() => onScore(r)}><Pencil className='size-3.5' /></Button>
        )}
      </div>
      {r.status !== 'success'
        ? <div className='text-xs break-words text-destructive'>{r.errorMsg}</div>
        : <pre className='max-h-48 overflow-auto rounded bg-muted/50 p-2 text-xs break-words whitespace-pre-wrap'>{r.output}</pre>}
      {r.detail?.judge_reason && <div className='text-xs text-muted-foreground'>评审：{r.detail.judge_reason}</div>}
      {r.detail?.note && <div className='text-xs text-amber-600'>{r.detail.note}</div>}
      {r.detail?.rules?.filter((x) => !x.passed && !x.skipped).map((x, i) => (
        <div key={i} className='text-xs text-muted-foreground'>规则 {x.type} 未通过：{x.reason}</div>
      ))}
    </div>
  )
}

function Compare({ task, cands }: { task: EvalTask; cands: EvalCandidate[] }) {
  const qc = useQueryClient()
  const ws = useWorkspaceId()
  const [filter, setFilter] = useState('')
  const [page, setPage] = useState(1)
  const [scoring, setScoring] = useState<EvalResult | null>(null)
  const key = ['eval-results', ws, task.id, filter, page]
  const { data, isLoading } = useQuery({
    queryKey: key,
    queryFn: () => evalTaskApi.results(task.id, { filter: filter || undefined, page, pageSize: PAGE_SIZE }),
    enabled: ws != null,
    refetchInterval: task.status === 'running' ? 5000 : false,
  })
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ['eval-results', ws, task.id] })
    qc.invalidateQueries({ queryKey: ['eval-report', ws, task.id] })
  }
  const totalPages = Math.max(1, Math.ceil((data?.total ?? 0) / PAGE_SIZE))
  const sel = 'h-8 rounded-md border bg-background px-2 text-sm text-foreground dark:scheme-dark'
  const resultOf = (row: EvalCompareRow, id: number) => row.results.find((r) => r.candidateId === id)
  return (
    <Card>
      <CardHeader className='flex-row items-center justify-between'>
        <CardTitle className='text-base'>逐条对比</CardTitle>
        <select className={sel} value={filter} onChange={(e) => { setFilter(e.target.value); setPage(1) }}>
          <option value=''>全部样本</option>
          <option value='worse_than_baseline'>候选差于基线</option>
          <option value='failed'>存在失败</option>
          <option value='reviewed'>已人工复核</option>
        </select>
      </CardHeader>
      <CardContent className='space-y-3'>
        {isLoading && <p className='text-sm text-muted-foreground'>加载中…</p>}
        {data?.items.length === 0 && <p className='text-sm text-muted-foreground'>暂无数据</p>}
        {data?.items.map((row) => (
          <div key={row.item.id} className='space-y-2 rounded-md border p-3'>
            <div className='grid gap-2 sm:grid-cols-2'>
              <div>
                <div className='text-xs text-muted-foreground'>输入</div>
                <pre className='max-h-32 overflow-auto rounded bg-muted/50 p-2 text-xs break-words whitespace-pre-wrap'>{JSON.stringify(row.item.input, null, 2)}</pre>
              </div>
              <div>
                <div className='text-xs text-muted-foreground'>期望输出</div>
                <pre className='max-h-32 overflow-auto rounded bg-muted/50 p-2 text-xs break-words whitespace-pre-wrap'>
                  {row.item.expectedOutput == null ? '-' : typeof row.item.expectedOutput === 'string' ? row.item.expectedOutput : JSON.stringify(row.item.expectedOutput, null, 2)}
                </pre>
              </div>
            </div>
            <div className='grid gap-3' style={{ gridTemplateColumns: `repeat(${cands.length}, minmax(0, 1fr))` }}>
              {cands.map((c) => (
                <div key={c.id} className='min-w-0'>
                  <div className='mb-1 text-xs font-medium'>{c.name}{c.kind === 'baseline' && '（基线）'}</div>
                  <ResultCell r={resultOf(row, c.id)} onScore={setScoring} />
                </div>
              ))}
            </div>
          </div>
        ))}
        <div className='flex items-center justify-end gap-2 text-sm'>
          <span className='text-muted-foreground'>第 {page} / {totalPages} 页，共 {data?.total ?? 0} 条</span>
          <Button variant='outline' size='sm' disabled={page <= 1} onClick={() => setPage(page - 1)}>上一页</Button>
          <Button variant='outline' size='sm' disabled={page >= totalPages} onClick={() => setPage(page + 1)}>下一页</Button>
        </div>
      </CardContent>
      <ScoreDialog taskId={task.id} target={scoring} onClose={() => setScoring(null)} onSaved={refresh} />
    </Card>
  )
}

function PublishDialog({ task, cand, onClose, onDone }: { task: EvalTask; cand: EvalCandidate | null; onClose: () => void; onDone: () => void }) {
  const [activate, setActivate] = useState(false)
  const existing = !!cand?.sceneVersionId
  const pub = useMutation({
    mutationFn: () => evalTaskApi.publish(task.id, cand!.id, existing ? true : activate),
    onSuccess: (r) => {
      toast.success(r.created ? `已发布为 v${r.versionNo}${r.activated ? '并设为生效' : '（未生效）'}` : '已设为生效')
      onDone(); onClose()
    },
  })
  return (
    <Dialog open={!!cand} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle>{existing ? '设为生效' : '发布为 Scene 新版本'}：{cand?.name}</DialogTitle>
          <DialogDescription>
            {existing ? '该候选对应已有版本，不会重复创建版本，仅切换生效版本。' : '将候选配置保存为 Scene 新版本（不可变），版本备注注明来源评测任务。'}
          </DialogDescription>
        </DialogHeader>
        {!existing && (
          <label className='flex items-center gap-2 text-sm'>
            <Checkbox checked={activate} onCheckedChange={(v) => setActivate(v === true)} />同时设为生效版本（立即影响线上调用）
          </label>
        )}
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button disabled={pub.isPending} onClick={() => pub.mutate()}>{existing ? '设为生效' : '发布'}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function EvalTaskDetail({ taskId }: { taskId: number }) {
  const qc = useQueryClient()
  const ws = useWorkspaceId()
  const taskKey = ['eval-task', ws, taskId]
  const task = useQuery({
    queryKey: taskKey,
    queryFn: () => evalTaskApi.get(taskId),
    enabled: ws != null,
    refetchInterval: (q) => (q.state.data?.status === 'running' || q.state.data?.status === 'pending' ? 2000 : false),
  })
  const t = task.data
  const report = useQuery({
    queryKey: ['eval-report', ws, taskId],
    queryFn: () => evalTaskApi.report(taskId),
    enabled: ws != null && !!t && t.status !== 'pending',
    refetchInterval: t?.status === 'running' ? 4000 : false,
  })
  const [publishing, setPublishing] = useState<EvalCandidate | null>(null)
  const [cancelling, setCancelling] = useState(false)
  const refresh = () => qc.invalidateQueries({ queryKey: ['eval-task', ws, taskId] })
  const start = useMutation({ mutationFn: () => evalTaskApi.start(taskId), onSuccess: () => { toast.success('已启动'); refresh() } })
  const cancel = useMutation({ mutationFn: () => evalTaskApi.cancel(taskId), onSuccess: () => { toast.success('已取消'); setCancelling(false); refresh() } })

  return (
    <PageShell
      backTo='/eval-tasks'
      title={t?.name ?? '评测任务'}
      description={t && <>评测集：{t.datasetName ?? `#${t.datasetId}`} · 创建于 {fmtTime(t.createdAt)} · {t.createdBy}</>}
      actions={
        <>
          {t?.status === 'pending' && <Button disabled={start.isPending} onClick={() => start.mutate()}>启动</Button>}
          {(t?.status === 'pending' || t?.status === 'running') && <Button variant='outline' onClick={() => setCancelling(true)}>取消任务</Button>}
        </>
      }
    >
      <WorkspaceGate>
        {t && (
          <div className='space-y-4'>
            <Card>
              <CardContent className='flex flex-wrap items-center gap-x-8 gap-y-2 pt-6 text-sm'>
                <div className='flex items-center gap-2'>状态：<TaskStatusBadge status={t.status} /></div>
                <div className='flex items-center gap-2'>进度：<ProgressBar done={t.doneCount} total={t.totalCount} /></div>
                <div>并发：{t.config.concurrency}</div>
                <div>通过线：{t.config.passScore}</div>
                {t.startedAt && <div>开始：{fmtTime(t.startedAt)}</div>}
                {t.finishedAt && <div>结束：{fmtTime(t.finishedAt)}</div>}
                {t.errorMsg && <div className='w-full text-destructive'>失败原因：{t.errorMsg}</div>}
              </CardContent>
            </Card>

            {t.status === 'pending' && <p className='text-sm text-muted-foreground'>任务尚未启动，点击右上角「启动」开始回放。启动后会真实调用上游模型并消耗 token。</p>}

            {report.data && (
              <Card>
                <CardHeader><CardTitle className='text-base'>对比报告{t.status === 'running' && <span className='ms-2 text-xs font-normal text-muted-foreground'>（基于已产生的结果，运行中实时更新）</span>}</CardTitle></CardHeader>
                <CardContent className='space-y-3'>
                  <ReportTable configs={report.data.configs} />
                  <p className='text-xs text-muted-foreground'>
                    口径：质量分以人工分优先；失败条目计入失败率，不计入质量分均值与延迟；通过率 = 最终分 ≥ {report.data.passScore} 的条目 / 该配置全部条目；格式合法率仅统计启用了格式类规则的条目。
                  </p>
                </CardContent>
              </Card>
            )}

            {t.status !== 'pending' && t.candidates && <Compare task={t} cands={t.candidates} />}

            {t.status === 'completed' && t.candidates && (
              <Card>
                <CardHeader><CardTitle className='text-base'>发布</CardTitle></CardHeader>
                <CardContent className='space-y-2'>
                  {t.candidates.filter((c) => c.kind === 'candidate').map((c) => (
                    <div key={c.id} className='flex items-center justify-between rounded-md border px-3 py-2 text-sm'>
                      <div>
                        {c.name}
                        {c.sceneVersionId && <Badge variant='outline' className='ms-2'>已有版本</Badge>}
                        {c.publishedVersionId && <Badge className='ms-2'>已发布</Badge>}
                      </div>
                      <Button size='sm' variant='outline' disabled={!!c.publishedVersionId} onClick={() => setPublishing(c)}>
                        {c.sceneVersionId ? '设为生效' : '发布为新版本'}
                      </Button>
                    </div>
                  ))}
                </CardContent>
              </Card>
            )}
            <PublishDialog task={t} cand={publishing} onClose={() => setPublishing(null)} onDone={refresh} />
            <ConfirmDialog
              open={cancelling}
              onOpenChange={setCancelling}
              title='取消评测任务'
              desc='取消后进行中的上游调用会被中断，已产生的结果保留，任务不可再重启。'
              confirmText='取消任务'
              cancelBtnText='返回'
              destructive
              isLoading={cancel.isPending}
              handleConfirm={() => cancel.mutate()}
            />
          </div>
        )}
      </WorkspaceGate>
    </PageShell>
  )
}
