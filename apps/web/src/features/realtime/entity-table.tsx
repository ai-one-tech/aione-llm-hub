import type { RealtimeEntity } from '@/api/types'
import { fmtNum } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { fmtMs, fmtRate } from './format'

type Dim = 'provider' | 'model'

/** 供应商/模型实时状态：并发、近 5 分钟调用与错误率、P95；异常项高亮。 */
export function EntityTable({ providers, models, dim, onDim }: {
  providers: RealtimeEntity[]
  models: RealtimeEntity[]
  dim: Dim
  onDim: (d: Dim) => void
}) {
  const rows = dim === 'provider' ? providers : models
  return (
    <Card>
      <CardHeader className='flex-row items-center justify-between space-y-0'>
        <CardTitle className='text-base'>供应商 / 模型实时状态</CardTitle>
        <Tabs value={dim} onValueChange={(v) => onDim(v as Dim)}>
          <TabsList>
            <TabsTrigger value='provider'>供应商</TabsTrigger>
            <TabsTrigger value='model'>模型</TabsTrigger>
          </TabsList>
        </Tabs>
      </CardHeader>
      <CardContent>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>名称</TableHead>
              <TableHead className='text-right'>当前并发</TableHead>
              <TableHead className='text-right'>近 5 分钟调用</TableHead>
              <TableHead className='text-right'>错误率</TableHead>
              <TableHead className='text-right'>P95 延迟</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.length === 0 && (
              <TableRow><TableCell colSpan={5} className='py-8 text-center text-muted-foreground'>近 5 分钟暂无调用</TableCell></TableRow>
            )}
            {rows.map((r) => (
              <TableRow key={r.id} data-abnormal={r.abnormal} className={r.abnormal ? 'bg-destructive/10' : undefined}>
                <TableCell>
                  <div className='flex items-center gap-2'>
                    <span className='font-medium'>{r.name}</span>
                    {r.desc && <span className='text-xs text-muted-foreground'>{r.desc}</span>}
                    {r.abnormal && <Badge variant='destructive'>异常</Badge>}
                  </div>
                </TableCell>
                <TableCell className='text-right tabular-nums'>{fmtNum(r.inflight)}</TableCell>
                <TableCell className='text-right tabular-nums'>{fmtNum(r.calls5m)}</TableCell>
                <TableCell className='text-right tabular-nums'>{fmtRate(r.errorRate)}</TableCell>
                <TableCell className='text-right tabular-nums'>{fmtMs(r.p95Ms)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </CardContent>
    </Card>
  )
}
