import { format } from 'date-fns'
import { Bar, CartesianGrid, ComposedChart, Legend, Line, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import type { RealtimePoint } from '@/api/types'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'

/** 近 60 分钟：每分钟成功/失败调用数（柱）与平均并发（线）。 */
export function TrendChart({ series }: { series: RealtimePoint[] }) {
  const tick = { fontSize: 12 }
  const empty = series.every((p) => p.calls === 0 && p.avgConcurrency === 0)
  const data = series.map((p) => ({
    label: format(new Date(p.timeMs), 'HH:mm'),
    success: p.calls - p.failCount,
    failed: p.failCount,
    concurrency: Number(p.avgConcurrency.toFixed(2)),
  }))
  return (
    <Card>
      <CardHeader><CardTitle className='text-sm font-medium'>近 60 分钟趋势</CardTitle></CardHeader>
      <CardContent>
        {empty ? (
          <p className='py-16 text-center text-muted-foreground'>暂无实时调用</p>
        ) : (
          <ResponsiveContainer width='100%' height={260}>
            <ComposedChart data={data}>
              <CartesianGrid strokeDasharray='3 3' vertical={false} />
              <XAxis dataKey='label' tick={tick} tickLine={false} axisLine={false} interval={9} />
              <YAxis yAxisId='calls' tick={tick} tickLine={false} axisLine={false} width={40} allowDecimals={false} />
              <YAxis yAxisId='conc' tick={tick} orientation='right' tickLine={false} axisLine={false} width={40} />
              <Tooltip contentStyle={tick} itemStyle={tick} labelStyle={tick} />
              <Legend wrapperStyle={tick} />
              <Bar yAxisId='calls' dataKey='success' name='成功调用 / 分' stackId='c' fill='var(--chart-2)' isAnimationActive={false} />
              <Bar yAxisId='calls' dataKey='failed' name='失败调用 / 分' stackId='c' fill='var(--chart-1)' isAnimationActive={false} />
              <Line yAxisId='conc' dataKey='concurrency' name='平均并发' stroke='var(--chart-3)' dot={false} isAnimationActive={false} />
            </ComposedChart>
          </ResponsiveContainer>
        )}
      </CardContent>
    </Card>
  )
}
