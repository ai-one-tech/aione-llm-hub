import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useNavigate, useSearch } from '@tanstack/react-router'
import { format, subDays } from 'date-fns'
import {
  Bar,
  BarChart,
  CartesianGrid,
  Legend,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import { usageApi } from '@/api/client'
import type { UsageRank } from '@/api/types'
import { useWorkspaceId } from '@/hooks/use-workspace'
import { fmtCost, fmtNum, fmtTokens } from '@/lib/format'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { PageShell } from '@/components/page-shell'
import { WorkspaceGate } from '@/components/workspace-gate'

const RANGES = { today: '今日', yesterday: '昨日', '7': '最近 7 天', '14': '最近 14 天', '30': '最近 30 天' } as const
// 整数形式的 key 会被 JS 排到最前，下拉顺序需显式指定
const RANGE_ORDER: (keyof typeof RANGES)[] = ['today', 'yesterday', '7', '14', '30']
const DIMS = { scene: '场景', version: '版本', model: '模型', apiKey: '虚拟密钥', clientIp: '来源 IP' } as const

type LogSearch = { sceneCode?: string; versionId?: string; modelId?: string; apiKeyId?: string; clientIp?: string; status?: string; from?: string; to?: string }

function Stat({ title, value, sub, raw, onClick }: { title: string; value: string; sub?: string; raw?: string; onClick?: () => void }) {
  return (
    <Card
      className={onClick ? 'cursor-pointer transition-colors hover:bg-muted/50' : undefined}
      onClick={onClick}
      title={onClick ? '点击查看对应请求日志' : undefined}
    >
      <CardHeader className='pb-2'><CardTitle className='text-sm font-medium text-muted-foreground'>{title}</CardTitle></CardHeader>
      <CardContent>
        <div className='text-2xl font-bold tabular-nums' title={raw}>{value}</div>
        {sub && <p className='text-xs text-muted-foreground'>{sub}</p>}
      </CardContent>
    </Card>
  )
}

export function Dashboard() {
  const ws = useWorkspaceId()
  const navigate = useNavigate()
  const search = useSearch({ from: '/_authenticated/dashboard/' })
  const days: keyof typeof RANGES = search.days ?? 'today'
  const dim: keyof typeof DIMS = search.dim ?? 'scene'
  // replace：切换 tab 不产生历史记录，返回键直接回到上一个页面
  const setDays = (v: keyof typeof RANGES) => navigate({ to: '.', search: (p) => ({ ...p, days: v }), replace: true })
  const setDim = (v: keyof typeof DIMS) => navigate({ to: '.', search: (p) => ({ ...p, dim: v }), replace: true })

  const today = format(new Date(), 'yyyy-MM-dd')
  const yesterday = format(subDays(new Date(), 1), 'yyyy-MM-dd')
  const to = days === 'yesterday' ? yesterday : today
  const from = days === 'today' ? today : days === 'yesterday' ? yesterday : format(subDays(new Date(), Number(days) - 1), 'yyyy-MM-dd')

  const [sort, setSort] = useState<'token' | 'cost'>('token')
  const trend = useQuery({ queryKey: ['usage-trend', ws, from, to], queryFn: () => usageApi.trend({ from, to }), enabled: ws != null })
  const rank = useQuery({ queryKey: ['usage-rank', ws, dim, sort, from, to], queryFn: () => usageApi.rank({ by: dim, from, to, limit: 10, sort }), enabled: ws != null })

  const sum = (k: 'callCount' | 'failCount' | 'promptTokens' | 'completionTokens' | 'totalTokens' | 'cost') =>
    (trend.data ?? []).reduce((a, p) => a + p[k], 0)
  const calls = sum('callCount')
  const failRate = calls ? ((sum('failCount') / calls) * 100).toFixed(1) : '0.0'

  // 跳转请求日志：带上当前统计时间范围，缺失的筛选条件由日志页补充展示
  const goLogs = (extra: LogSearch = {}, range: { from: string; to: string } = { from, to }) =>
    navigate({ to: '/call-logs', search: { from: `${range.from}T00:00`, to: `${range.to}T23:59`, ...extra } })
  const rankFilter = (r: UsageRank): LogSearch => {
    switch (dim) {
      case 'scene': return { sceneCode: r.desc } // 场景排行：label 是名称，desc 才是 sceneCode
      case 'version': return { versionId: String(r.id) }
      case 'model': return { modelId: String(r.id) }
      case 'clientIp': return r.label === '未知' ? {} : { clientIp: r.label } // 历史数据无 IP，无法按其筛选
      default: return { apiKeyId: String(r.id) }
    }
  }
  // 点击某天的柱子：查看当天的请求日志
  const onBar = (d: { payload?: { date?: string }; date?: string }) => {
    const date = d.payload?.date ?? d.date
    if (date) goLogs({}, { from: date, to: date })
  }
  const tick = { fontSize: 12 }
  const chart = (trend.data ?? []).map((p) => ({ ...p, label: p.date.slice(5) }))

  return (
    <PageShell
      title='用量统计'
      description='按天聚合的调用次数、token 用量与费用（评测调用不计入；费用按调用当时的模型单价计算，自单价配置后的调用起统计）。'
      actions={
        <Select value={days} onValueChange={(v) => setDays(v as keyof typeof RANGES)}>
          <SelectTrigger className='w-36'><SelectValue /></SelectTrigger>
          <SelectContent>{RANGE_ORDER.map((k) => <SelectItem key={k} value={k}>{RANGES[k]}</SelectItem>)}</SelectContent>
        </Select>
      }
    >
      <WorkspaceGate>
        <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-5'>
          <Stat title='调用次数' value={fmtNum(calls)} onClick={() => goLogs()} />
          <Stat title='失败率' value={`${failRate}%`} sub={`失败 ${fmtNum(sum('failCount'))} 次`} onClick={() => goLogs({ status: 'failed' })} />
          <Stat title='总 token' value={fmtTokens(sum('totalTokens'))} raw={fmtNum(sum('totalTokens'))} onClick={() => goLogs()} />
          <Stat title='总费用（元）' value={fmtCost(sum('cost'))} sub='按模型单价计算' onClick={() => goLogs()} />
          <Stat title='输入 / 输出 token' value={`${fmtTokens(sum('promptTokens'))} / ${fmtTokens(sum('completionTokens'))}`} raw={`${fmtNum(sum('promptTokens'))} / ${fmtNum(sum('completionTokens'))}`} onClick={() => goLogs()} />
        </div>

        <Card className='mt-4'>
          <CardHeader><CardTitle className='text-sm font-medium'>每日 token 趋势</CardTitle></CardHeader>
          <CardContent>
            {trend.data && calls === 0 ? (
              <p className='py-16 text-center text-muted-foreground'>所选时间范围内暂无调用数据</p>
            ) : (
              <ResponsiveContainer width='100%' height={280}>
                <BarChart data={chart} style={{ cursor: 'pointer' }}>
                  <CartesianGrid strokeDasharray='3 3' vertical={false} />
                  <XAxis dataKey='label' tick={tick} tickLine={false} axisLine={false} />
                  <YAxis tick={tick} tickLine={false} axisLine={false} width={56} tickFormatter={fmtTokens} />
                  <Tooltip formatter={(v) => `${fmtTokens(Number(v))}（${fmtNum(Number(v))}）`} contentStyle={tick} itemStyle={tick} labelStyle={tick} />
                  <Legend wrapperStyle={tick} />
                  <Bar dataKey='promptTokens' name='输入 token' stackId='t' fill='var(--chart-1)' onClick={onBar} />
                  <Bar dataKey='completionTokens' name='输出 token' stackId='t' fill='var(--chart-2)' radius={[4, 4, 0, 0]} onClick={onBar} />
                </BarChart>
              </ResponsiveContainer>
            )}
          </CardContent>
        </Card>

        <Card className='mt-4'>
          <CardHeader><CardTitle className='text-sm font-medium'>每日费用趋势（元）</CardTitle></CardHeader>
          <CardContent>
            {trend.data && calls === 0 ? (
              <p className='py-10 text-center text-muted-foreground'>所选时间范围内暂无调用数据</p>
            ) : (
              <ResponsiveContainer width='100%' height={220}>
                <BarChart data={chart} style={{ cursor: 'pointer' }}>
                  <CartesianGrid strokeDasharray='3 3' vertical={false} />
                  <XAxis dataKey='label' tick={tick} tickLine={false} axisLine={false} />
                  <YAxis tick={tick} tickLine={false} axisLine={false} width={56} tickFormatter={fmtCost} />
                  <Tooltip formatter={(v) => `${fmtCost(Number(v))} 元`} contentStyle={tick} itemStyle={tick} labelStyle={tick} />
                  <Bar dataKey='cost' name='费用' fill='var(--chart-3)' radius={[4, 4, 0, 0]} onClick={onBar} />
                </BarChart>
              </ResponsiveContainer>
            )}
          </CardContent>
        </Card>

        <Card className='mt-4'>
          <CardHeader className='flex flex-col items-start gap-3'>
            <div className='flex items-center gap-3'>
              <CardTitle className='text-base'>用量排行</CardTitle>
              <Tabs value={sort} onValueChange={(v) => setSort(v as 'token' | 'cost')}>
                <TabsList><TabsTrigger value='token'>按 token</TabsTrigger><TabsTrigger value='cost'>按费用</TabsTrigger></TabsList>
              </Tabs>
            </div>
            <Tabs value={dim} onValueChange={(v) => setDim(v as keyof typeof DIMS)}>
              <TabsList>{Object.entries(DIMS).map(([k, v]) => <TabsTrigger key={k} value={k}>{v}</TabsTrigger>)}</TabsList>
            </Tabs>
          </CardHeader>
          <CardContent>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className='w-12'>#</TableHead>
                  <TableHead>{DIMS[dim]}</TableHead>
                  <TableHead className='text-end'>调用次数</TableHead>
                  <TableHead className='text-end'>失败</TableHead>
                  <TableHead className='text-end'>输入 token</TableHead>
                  <TableHead className='text-end'>输出 token</TableHead>
                  <TableHead className='text-end'>总 token</TableHead>
                  <TableHead className='text-end'>费用（元）</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rank.data?.length === 0 && <TableRow><TableCell colSpan={8} className='h-20 text-center text-muted-foreground'>暂无数据</TableCell></TableRow>}
                {rank.data?.map((r, i) => (
                  <TableRow key={`${r.id}-${r.label}`} className='cursor-pointer' title='点击查看对应请求日志' onClick={() => goLogs(rankFilter(r))}>
                    <TableCell>{i + 1}</TableCell>
                    <TableCell>
                      <div className='font-medium'>{r.label}</div>
                      {r.desc && <div className='text-xs text-muted-foreground'>{dim === 'model' ? `供应商：${r.desc}` : r.desc}</div>}
                    </TableCell>
                    <TableCell className='text-end tabular-nums'>{fmtNum(r.callCount)}</TableCell>
                    <TableCell className='text-end tabular-nums'>
                      {r.failCount > 0 ? (
                        <button
                          type='button'
                          className='text-destructive underline-offset-2 hover:underline'
                          title='仅查看失败的请求日志'
                          onClick={(e) => { e.stopPropagation(); goLogs({ ...rankFilter(r), status: 'failed' }) }}
                        >{fmtNum(r.failCount)}</button>
                      ) : fmtNum(r.failCount)}
                    </TableCell>
                    <TableCell className='text-end tabular-nums' title={fmtNum(r.promptTokens)}>{fmtTokens(r.promptTokens)}</TableCell>
                    <TableCell className='text-end tabular-nums' title={fmtNum(r.completionTokens)}>{fmtTokens(r.completionTokens)}</TableCell>
                    <TableCell className='text-end font-medium tabular-nums' title={fmtNum(r.totalTokens)}>{fmtTokens(r.totalTokens)}</TableCell>
                    <TableCell className='text-end font-medium tabular-nums' title={String(r.cost)}>{fmtCost(r.cost)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </CardContent>
        </Card>
      </WorkspaceGate>
    </PageShell>
  )
}
