import type { ComponentType, ReactNode } from 'react'
import { Activity, CalendarClock, Gauge, Hourglass, Layers, Repeat2, Timer, TriangleAlert } from 'lucide-react'
import { Area, AreaChart, ResponsiveContainer } from 'recharts'
import type { Realtime, RealtimePoint } from '@/api/types'
import { fmtNum } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Card, CardContent } from '@/components/ui/card'
import { fmtDecimal, fmtMs, fmtRate } from './format'

type Tone = 'neutral' | 'good' | 'warn' | 'bad'
const TONE_TEXT: Record<Tone, string> = { neutral: '', good: 'text-emerald-600', warn: 'text-amber-600', bad: 'text-destructive' }
const TONE_ICON: Record<Tone, string> = {
  neutral: 'bg-primary/10 text-primary',
  good: 'bg-emerald-500/10 text-emerald-600',
  warn: 'bg-amber-500/10 text-amber-600',
  bad: 'bg-destructive/10 text-destructive',
}

function Spark({ data, color }: { data: number[]; color: string }) {
  return (
    <div className='-mx-6 h-12' aria-hidden>
      <ResponsiveContainer width='100%' height='100%'>
        <AreaChart data={data.map((v) => ({ v }))} margin={{ top: 4, right: 0, bottom: 0, left: 0 }}>
          <Area type='monotone' dataKey='v' stroke={color} strokeWidth={1.5} fill={color} fillOpacity={0.15} isAnimationActive={false} />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  )
}

/** 统一的指标卡：图标 + 标题 + 主数值 + 说明 + 自定义内容（迷你图 / 占比条等）。 */
function Metric({ icon: Icon, title, value, hint, tone = 'neutral', spark, children }: {
  icon: ComponentType<{ className?: string }>
  title: string
  value?: ReactNode
  hint?: ReactNode
  tone?: Tone
  spark?: ReactNode
  children?: ReactNode
}) {
  return (
    <Card className={cn('gap-3 overflow-hidden', spark && 'pb-0')}>
      <CardContent className='space-y-3'>
        <div className='flex items-center gap-2.5'>
          <span className={cn('flex size-8 shrink-0 items-center justify-center rounded-lg', TONE_ICON[tone])}>
            <Icon className='size-4' />
          </span>
          <span className='text-sm font-medium text-muted-foreground'>{title}</span>
        </div>
        {value != null && <div className={cn('text-3xl font-bold tabular-nums tracking-tight', TONE_TEXT[tone])}>{value}</div>}
        {hint && <p className='text-xs text-muted-foreground'>{hint}</p>}
        {children}
      </CardContent>
      {spark && <CardContent className='px-6'>{spark}</CardContent>}
    </Card>
  )
}

/** 横向占比条：parts 按数值比例堆叠。 */
function StackBar({ parts }: { parts: { value: number; className: string; label: string }[] }) {
  const total = parts.reduce((a, p) => a + p.value, 0)
  return (
    <div className='flex h-2 w-full overflow-hidden rounded-full bg-muted' role='img' aria-label={parts.map((p) => `${p.label} ${p.value}`).join('，')}>
      {total > 0 && parts.filter((p) => p.value > 0).map((p) => <div key={p.label} className={p.className} style={{ width: `${(p.value / total) * 100}%` }} />)}
    </div>
  )
}

/** 数值 + 相对长度条（用于延迟分位数对比）。 */
function BarRow({ label, text, ratio }: { label: string; text: string; ratio: number }) {
  return (
    <div className='space-y-1'>
      <div className='flex items-center justify-between text-sm'>
        <span className='text-muted-foreground'>{label}</span>
        <span className='font-semibold tabular-nums'>{text}</span>
      </div>
      <div className='h-1.5 w-full overflow-hidden rounded-full bg-muted'>
        <div className='h-full rounded-full bg-[var(--chart-2)]' style={{ width: `${Math.max(0, Math.min(1, ratio)) * 100}%` }} />
      </div>
    </div>
  )
}

function Percentiles({ rows }: { rows: { label: string; ms: number | null }[] }) {
  const max = Math.max(0, ...rows.map((r) => r.ms ?? 0))
  return (
    <div className='space-y-3'>
      {rows.map((r) => <BarRow key={r.label} label={r.label} text={fmtMs(r.ms)} ratio={r.ms != null && max > 0 ? r.ms / max : 0} />)}
    </div>
  )
}

const last30 = (s: RealtimePoint[]) => s.slice(-30)

function errorTone(rate: number | null): Tone {
  if (rate == null) return 'neutral'
  if (rate < 0.01) return 'good'
  if (rate < 0.05) return 'warn'
  return 'bad'
}

/** 实时调用指标：并发、QPS、错误率、调用次数、延迟、首字延迟、token 吞吐、降级占比。 */
export function OverviewCards({ d }: { d: Realtime }) {
  const { w1, w5, w15 } = d
  const spark = last30(d.series)
  const success5 = Math.max(0, w5.calls - w5.failCount - w5.interrupted)
  const tIn = w1.promptTokens
  const tOut = w1.completionTokens
  return (
    <div className='space-y-4'>
      <div className='grid gap-4 sm:grid-cols-2 xl:grid-cols-4'>
        <Metric
          icon={Activity}
          title='当前并发'
          value={fmtNum(d.inflight)}
          hint='进行中的网关调用（流式持续期间计入）'
          spark={<Spark data={spark.map((p) => p.avgConcurrency)} color='var(--chart-3)' />}
        />
        <Metric
          icon={Gauge}
          title='QPS'
          value={fmtDecimal(d.qps)}
          hint='最近 60 秒每秒完成的调用数'
          spark={<Spark data={spark.map((p) => p.calls / 60)} color='var(--chart-2)' />}
        />
        <Metric
          icon={w5.errorRate != null && w5.errorRate >= 0.05 ? TriangleAlert : Timer}
          title='错误率（近 5 分钟）'
          value={fmtRate(w5.errorRate)}
          tone={errorTone(w5.errorRate)}
          hint={`失败 ${fmtNum(w5.failCount)} 次 · 中断 ${fmtNum(w5.interrupted)} 次`}
        >
          <StackBar
            parts={[
              { value: success5, className: 'bg-[var(--chart-2)]', label: '成功' },
              { value: w5.interrupted, className: 'bg-amber-400', label: '中断' },
              { value: w5.failCount, className: 'bg-destructive', label: '失败' },
            ]}
          />
        </Metric>
        <Metric icon={CalendarClock} title='今日累计调用' value={fmtNum(d.todayCalls)}>
          <div className='grid grid-cols-3 gap-2 rounded-lg bg-muted/50 p-2 text-center'>
            {([['近 1 分钟', w1.calls], ['近 5 分钟', w5.calls], ['近 15 分钟', w15.calls]] as const).map(([label, n]) => (
              <div key={label}>
                <div className='text-base font-semibold tabular-nums'>{fmtNum(n)}</div>
                <div className='text-[11px] text-muted-foreground'>{label}</div>
              </div>
            ))}
          </div>
        </Metric>
      </div>

      <div className='grid gap-4 md:grid-cols-2 xl:grid-cols-4'>
        <Metric icon={Hourglass} title='延迟（近 5 分钟，成功调用）'>
          <Percentiles rows={[{ label: 'P50', ms: w5.p50Ms }, { label: 'P95', ms: w5.p95Ms }, { label: 'P99', ms: w5.p99Ms }]} />
        </Metric>
        <Metric icon={Timer} title='首字延迟（流式，近 5 分钟）'>
          <Percentiles rows={[{ label: 'P50', ms: w5.ttfbP50Ms }, { label: 'P95', ms: w5.ttfbP95Ms }]} />
        </Metric>
        <Metric icon={Layers} title='token 吞吐（近 1 分钟）'>
          <div className='grid grid-cols-2 gap-3'>
            <div>
              <div className='text-2xl font-bold tabular-nums'>{fmtNum(tIn)}</div>
              <div className='text-xs text-muted-foreground'>输入 / 分</div>
            </div>
            <div>
              <div className='text-2xl font-bold tabular-nums'>{fmtNum(tOut)}</div>
              <div className='text-xs text-muted-foreground'>输出 / 分</div>
            </div>
          </div>
          <StackBar
            parts={[
              { value: tIn, className: 'bg-[var(--chart-1)]', label: '输入' },
              { value: tOut, className: 'bg-[var(--chart-2)]', label: '输出' },
            ]}
          />
        </Metric>
        <Metric
          icon={Repeat2}
          title='降级占比（近 5 分钟）'
          value={fmtRate(w5.fallbackRate)}
          tone={w5.fallbackRate != null && w5.fallbackRate >= 0.1 ? 'warn' : 'neutral'}
          hint={`使用备用模型 ${fmtNum(w5.fallbackCount)} 次`}
        >
          <StackBar
            parts={[
              { value: w5.fallbackCount, className: 'bg-amber-400', label: '降级' },
              { value: Math.max(0, w5.calls - w5.fallbackCount), className: 'bg-muted-foreground/20', label: '正常' },
            ]}
          />
        </Metric>
      </div>
    </div>
  )
}
