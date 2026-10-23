import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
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
import { useWorkspaceId } from '@/hooks/use-workspace'
import { fmtNum } from '@/lib/format'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { PageShell } from '@/components/page-shell'
import { WorkspaceGate } from '@/components/workspace-gate'

const RANGES = { '7': '最近 7 天', '14': '最近 14 天', '30': '最近 30 天' } as const
const DIMS = { scene: 'Scene', version: '版本', model: '模型', apiKey: 'API Key' } as const

function Stat({ title, value, sub }: { title: string; value: string; sub?: string }) {
  return (
    <Card>
      <CardHeader className='pb-2'><CardTitle className='text-sm font-medium text-muted-foreground'>{title}</CardTitle></CardHeader>
      <CardContent>
        <div className='text-2xl font-bold tabular-nums'>{value}</div>
        {sub && <p className='text-xs text-muted-foreground'>{sub}</p>}
      </CardContent>
    </Card>
  )
}

export function Dashboard() {
  const ws = useWorkspaceId()
  const [days, setDays] = useState<keyof typeof RANGES>('7')
  const [dim, setDim] = useState<keyof typeof DIMS>('scene')

  const to = format(new Date(), 'yyyy-MM-dd')
  const from = format(subDays(new Date(), Number(days) - 1), 'yyyy-MM-dd')

  const trend = useQuery({ queryKey: ['usage-trend', ws, from, to], queryFn: () => usageApi.trend({ from, to }), enabled: ws != null })
  const rank = useQuery({ queryKey: ['usage-rank', ws, dim, from, to], queryFn: () => usageApi.rank({ by: dim, from, to, limit: 10 }), enabled: ws != null })

  const sum = (k: 'callCount' | 'failCount' | 'promptTokens' | 'completionTokens' | 'totalTokens') =>
    (trend.data ?? []).reduce((a, p) => a + p[k], 0)
  const calls = sum('callCount')
  const failRate = calls ? ((sum('failCount') / calls) * 100).toFixed(1) : '0.0'
  const chart = (trend.data ?? []).map((p) => ({ ...p, label: p.date.slice(5) }))

  return (
    <PageShell
      title='用量看板'
      description='按天聚合的调用次数与 token 用量（评测调用不计入）。'
      actions={
        <Select value={days} onValueChange={(v) => setDays(v as keyof typeof RANGES)}>
          <SelectTrigger className='w-36'><SelectValue /></SelectTrigger>
          <SelectContent>{Object.entries(RANGES).map(([k, v]) => <SelectItem key={k} value={k}>{v}</SelectItem>)}</SelectContent>
        </Select>
      }
    >
      <WorkspaceGate>
        <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-4'>
          <Stat title='调用次数' value={fmtNum(calls)} />
          <Stat title='失败率' value={`${failRate}%`} sub={`失败 ${fmtNum(sum('failCount'))} 次`} />
          <Stat title='总 token' value={fmtNum(sum('totalTokens'))} />
          <Stat title='输入 / 输出 token' value={`${fmtNum(sum('promptTokens'))} / ${fmtNum(sum('completionTokens'))}`} />
        </div>

        <Card className='mt-4'>
          <CardHeader><CardTitle className='text-base'>每日 token 趋势</CardTitle></CardHeader>
          <CardContent>
            {trend.data && calls === 0 ? (
              <p className='py-16 text-center text-muted-foreground'>所选时间范围内暂无调用数据</p>
            ) : (
              <ResponsiveContainer width='100%' height={280}>
                <BarChart data={chart}>
                  <CartesianGrid strokeDasharray='3 3' vertical={false} />
                  <XAxis dataKey='label' tickLine={false} axisLine={false} />
                  <YAxis tickLine={false} axisLine={false} width={56} />
                  <Tooltip />
                  <Legend />
                  <Bar dataKey='promptTokens' name='输入 token' stackId='t' fill='var(--chart-1)' />
                  <Bar dataKey='completionTokens' name='输出 token' stackId='t' fill='var(--chart-2)' radius={[4, 4, 0, 0]} />
                </BarChart>
              </ResponsiveContainer>
            )}
          </CardContent>
        </Card>

        <Card className='mt-4'>
          <CardHeader className='flex-row items-center justify-between'>
            <CardTitle className='text-base'>用量排行（按 token）</CardTitle>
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
                </TableRow>
              </TableHeader>
              <TableBody>
                {rank.data?.length === 0 && <TableRow><TableCell colSpan={7} className='h-20 text-center text-muted-foreground'>暂无数据</TableCell></TableRow>}
                {rank.data?.map((r, i) => (
                  <TableRow key={r.id}>
                    <TableCell>{i + 1}</TableCell>
                    <TableCell>
                      <div className='font-medium'>{r.label}</div>
                      {r.desc && <div className='text-xs text-muted-foreground'>{dim === 'model' ? `供应商：${r.desc}` : r.desc}</div>}
                    </TableCell>
                    <TableCell className='text-end tabular-nums'>{fmtNum(r.callCount)}</TableCell>
                    <TableCell className='text-end tabular-nums'>{fmtNum(r.failCount)}</TableCell>
                    <TableCell className='text-end tabular-nums'>{fmtNum(r.promptTokens)}</TableCell>
                    <TableCell className='text-end tabular-nums'>{fmtNum(r.completionTokens)}</TableCell>
                    <TableCell className='text-end font-medium tabular-nums'>{fmtNum(r.totalTokens)}</TableCell>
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
