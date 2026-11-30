import type { ComponentType, ReactNode } from 'react'
import { ArrowDown, ArrowUp, Cpu, Database, Inbox, Server } from 'lucide-react'
import type { RealtimeSystem } from '@/api/types'
import { fmtNum } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { fmtBps, fmtBytes, fmtDecimal, fmtMs, fmtPercent, fmtRate, fmtUptime } from './format'

function levelOf(pct: number | null): 'good' | 'warn' | 'bad' {
  if (pct == null) return 'good'
  if (pct >= 85) return 'bad'
  if (pct >= 70) return 'warn'
  return 'good'
}
const BAR_COLOR = { good: 'bg-emerald-500', warn: 'bg-amber-400', bad: 'bg-destructive' }
const TEXT_COLOR = { good: '', warn: 'text-amber-600', bad: 'text-destructive' }

/** 水位条：标签 + 百分比 + 进度条 + 说明；命中诊断规则（hot）时强制按严重色展示。 */
function Gauge({ label, percent, detail, hot }: { label: ReactNode; percent: number | null; detail?: ReactNode; hot?: boolean }) {
  const level = hot ? 'bad' : levelOf(percent)
  return (
    <div className='space-y-1.5' data-warn={hot || undefined}>
      <div className='flex items-center justify-between gap-3'>
        <span className='flex items-center gap-2 text-sm text-muted-foreground'>{label}</span>
        <span className={cn('text-xl font-bold tabular-nums', TEXT_COLOR[level])}>{fmtPercent(percent)}</span>
      </div>
      <div className='h-2 w-full overflow-hidden rounded-full bg-muted'>
        <div className={cn('h-full rounded-full transition-all', BAR_COLOR[level])} style={{ width: `${Math.max(0, Math.min(100, percent ?? 0))}%` }} />
      </div>
      {detail && <div className='text-xs tabular-nums text-muted-foreground'>{detail}</div>}
    </div>
  )
}

/** 小色块指标：数值在上，标签在下。 */
function Stat({ label, value, warn, icon }: { label: string; value: ReactNode; warn?: boolean; icon?: ReactNode }) {
  return (
    <div className='min-w-0 rounded-lg bg-muted/50 px-3 py-2' data-warn={warn || undefined}>
      <div className={cn('flex items-center gap-1 truncate text-sm font-semibold tabular-nums', warn && 'text-destructive')}>
        {icon}
        {value}
      </div>
      <div className='truncate text-[11px] text-muted-foreground'>{label}</div>
    </div>
  )
}

function Panel({ icon: Icon, title, badge, children }: { icon: ComponentType<{ className?: string }>; title: string; badge?: ReactNode; children: ReactNode }) {
  return (
    <Card className='gap-4'>
      <CardHeader className='flex-row items-center justify-between space-y-0'>
        <div className='flex items-center gap-2.5'>
          <span className='flex size-8 items-center justify-center rounded-lg bg-primary/10 text-primary'><Icon className='size-4' /></span>
          <CardTitle className='text-sm font-medium'>{title}</CardTitle>
        </div>
        {badge}
      </CardHeader>
      <CardContent className='space-y-4'>{children}</CardContent>
    </Card>
  )
}

const BASIS: Record<string, string> = { container: '容器限额', host: '宿主机' }
const basisBadge = (b: string) => (b ? <Badge variant='outline'>{BASIS[b] ?? b}</Badge> : null)

/** 系统与框架：主机/容器、Go 运行时、HTTP 框架（gin）、数据库连接池与日志队列。命中诊断规则的指标高亮。 */
export function SystemSection({ system }: { system: RealtimeSystem }) {
  const { host, runtime, http, db, logQueue, alerts } = system
  // 只展示开放给 LLM 调用的网关路由，管理后台等接口不在此排行（数据库仍照常记录）
  const gatewayRoutes = http.routes.filter((r) => r.route.startsWith('/v1/'))
  const hot = (rule: string) => alerts.some((a) => a.rule === rule)
  const queuePct = logQueue.cap > 0 ? (logQueue.len / logQueue.cap) * 100 : null
  return (
    <div className='space-y-4'>
      <div className='grid gap-4 md:grid-cols-2 xl:grid-cols-4'>
        <Panel icon={Server} title='主机 / 容器'>
          <Gauge label={<>CPU {basisBadge(host.cpuBasis)}</>} percent={host.cpuPercent} hot={hot('cpu_high')} />
          <Gauge
            label={<>内存 {basisBadge(host.memBasis)}</>}
            percent={host.memPercent}
            hot={hot('mem_high')}
            detail={`${fmtBytes(host.memUsedBytes)} / ${fmtBytes(host.memTotalBytes)}`}
          />
          <Gauge label='磁盘' percent={host.diskPercent} />
          <div className='grid grid-cols-2 gap-2'>
            <Stat label='Load 1 / 5 / 15' value={`${fmtDecimal(host.load1)} / ${fmtDecimal(host.load5)} / ${fmtDecimal(host.load15)}`} />
            <Stat label='Swap' value={`${fmtBytes(host.swapUsedBytes)} / ${fmtBytes(host.swapTotalBytes)}`} />
            <Stat label='网络 接收' value={fmtBps(host.netRxBps)} icon={<ArrowDown className='size-3 shrink-0 text-emerald-600' />} />
            <Stat label='网络 发送' value={fmtBps(host.netTxBps)} icon={<ArrowUp className='size-3 shrink-0 text-sky-600' />} />
          </div>
        </Panel>

        <Panel icon={Cpu} title='Go 运行时'>
          <div className='flex items-end justify-between'>
            <div>
              <div className={cn('text-3xl font-bold tabular-nums', hot('goroutine_growth') && 'text-destructive')} data-warn={hot('goroutine_growth') || undefined}>
                {fmtNum(runtime.goroutines)}
              </div>
              <div className='text-xs text-muted-foreground'>goroutine</div>
            </div>
            <div className='text-right'>
              <div className='text-sm font-semibold tabular-nums'>{fmtUptime(runtime.uptimeSeconds)}</div>
              <div className='text-xs text-muted-foreground'>运行时长</div>
            </div>
          </div>
          <div className='grid grid-cols-2 gap-2'>
            <Stat label='堆（使用中）' value={fmtBytes(runtime.heapInuseBytes)} />
            <Stat label='堆（已分配）' value={fmtBytes(runtime.heapAllocBytes)} />
            <Stat label='GC 次数' value={fmtNum(runtime.gcCount)} />
            <Stat label='GC 最大暂停' value={`${runtime.gcPauseMaxMs.toFixed(2)} ms`} warn={hot('gc_pause')} />
            <Stat label='文件描述符' value={runtime.fds == null ? '—' : fmtNum(runtime.fds)} />
          </div>
        </Panel>

        <Panel icon={Database} title='数据库连接池'>
          <Gauge label='使用率' percent={db.usagePercent} hot={hot('db_pool')} detail={`使用中 ${db.acquired} / 上限 ${db.max}`} />
          <div className='grid grid-cols-2 gap-2'>
            <Stat label='空闲连接' value={db.idle} />
            <Stat label='等待连接（累计）' value={`${fmtNum(db.waitCount)} 次`} warn={hot('db_pool') && db.waitCount > 0} />
            <Stat label='等待时长（累计）' value={fmtMs(db.waitDurationMs)} />
          </div>
        </Panel>

        <Panel icon={Inbox} title='调用日志队列'>
          <Gauge label='使用率' percent={queuePct} hot={hot('log_queue')} detail={`队列深度 ${fmtNum(logQueue.len)} / 容量 ${fmtNum(logQueue.cap)}`} />
          <div className='grid grid-cols-2 gap-2'>
            <Stat label='已写入' value={fmtNum(logQueue.written)} />
            <Stat label='丢弃（队列满）' value={fmtNum(logQueue.dropped)} warn={logQueue.dropped > 0 && hot('log_queue')} />
            <Stat label='写库失败' value={fmtNum(logQueue.failed)} />
          </div>
        </Panel>
      </div>

      <Card>
        <CardHeader className='flex-row items-center justify-between space-y-0'>
          <CardTitle className='text-base'>HTTP 框架（gin）</CardTitle>
          <span className='text-sm text-muted-foreground'>进行中请求 <b className='tabular-nums'>{fmtNum(http.inflight)}</b></span>
        </CardHeader>
        <CardContent className='space-y-4'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>路由组</TableHead>
                <TableHead className='text-right'>进行中</TableHead>
                <TableHead className='text-right'>RPS</TableHead>
                <TableHead className='text-right'>近 5 分钟请求</TableHead>
                <TableHead className='text-right'>2xx / 4xx / 5xx</TableHead>
                <TableHead className='text-right'>5xx 占比</TableHead>
                <TableHead className='text-right'>P50 / P95 / P99</TableHead>
                <TableHead className='text-right'>响应流量</TableHead>
                <TableHead className='text-right'>panic</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {http.groups.map((g) => (
                <TableRow key={g.name} data-group={g.name}>
                  <TableCell>{{ gateway: '网关调用 /v1/*', admin: '管理端 /api/admin/*', other: '其他' }[g.name] ?? g.name}</TableCell>
                  <TableCell className='text-right tabular-nums'>{fmtNum(g.inflight)}</TableCell>
                  <TableCell className='text-right tabular-nums'>{fmtDecimal(g.rps)}</TableCell>
                  <TableCell className='text-right tabular-nums'>{fmtNum(g.requests5m)}</TableCell>
                  <TableCell className='text-right tabular-nums'>{`${fmtNum(g.s2xx + g.s3xx)} / ${fmtNum(g.s4xx)} / ${fmtNum(g.s5xx)}`}</TableCell>
                  <TableCell className={cn('text-right tabular-nums', hot('http_5xx') && 'font-semibold text-destructive')}>{fmtRate(g.rate5xx)}</TableCell>
                  <TableCell className='text-right tabular-nums'>{`${fmtMs(g.p50Ms)} / ${fmtMs(g.p95Ms)} / ${fmtMs(g.p99Ms)}`}</TableCell>
                  <TableCell className='text-right tabular-nums'>{fmtBps(g.bytesPerSec)}</TableCell>
                  <TableCell className='text-right tabular-nums'>{fmtNum(g.panics)}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          {gatewayRoutes.length > 0 && (
            <div>
              <p className='mb-2 text-sm font-medium'>请求最多的路由（近 5 分钟）</p>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>路由模板</TableHead>
                    <TableHead className='text-right'>请求数</TableHead>
                    <TableHead className='text-right'>5xx</TableHead>
                    <TableHead className='text-right'>P95</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {gatewayRoutes.map((r) => (
                    <TableRow key={r.route}>
                      <TableCell className='font-mono text-xs'>{r.route}</TableCell>
                      <TableCell className='text-right tabular-nums'>{fmtNum(r.requests)}</TableCell>
                      <TableCell className='text-right tabular-nums'>{fmtNum(r.s5xx)}</TableCell>
                      <TableCell className='text-right tabular-nums'>{fmtMs(r.p95Ms)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
