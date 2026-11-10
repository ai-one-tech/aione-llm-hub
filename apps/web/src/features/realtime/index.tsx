import { useState } from 'react'
import { format } from 'date-fns'
import { Pause, Play } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { PageShell } from '@/components/page-shell'
import { WorkspaceGate } from '@/components/workspace-gate'
import { DiagnosticsBanner } from './diagnostics-banner'
import { EntityTable } from './entity-table'
import { fmtUptime } from './format'
import { OverviewCards } from './overview-cards'
import { SystemSection } from './system-section'
import { TrendChart } from './trend-chart'
import { useRealtime } from './use-realtime'

export function Realtime() {
  const [paused, setPaused] = useState(false)
  const [dim, setDim] = useState<'provider' | 'model'>('provider')
  const q = useRealtime(paused)
  const d = q.data

  const toggle = () => {
    if (paused) void q.refetch() // 恢复后立即刷新一次，再继续轮询
    setPaused(!paused)
  }

  return (
    <PageShell
      title='实时监控'
      description='网关调用与系统负载的实时指标（进程内数据，不落库，服务重启后清零）。'
      actions={
        <div className='flex items-center gap-3 text-sm text-muted-foreground'>
          {q.isError && <Badge variant='destructive'>连接异常{d ? '，显示的是上次成功的数据' : ''}</Badge>}
          {paused && <Badge variant='secondary'>已暂停</Badge>}
          {d && <span>统计起点：服务启动以来 {fmtUptime(d.uptimeSeconds)}</span>}
          {q.dataUpdatedAt > 0 && <span>最后更新 {format(new Date(q.dataUpdatedAt), 'HH:mm:ss')}</span>}
          <Button variant='outline' size='sm' onClick={toggle}>
            {paused ? <Play className='size-4' /> : <Pause className='size-4' />}
            {paused ? '恢复刷新' : '暂停刷新'}
          </Button>
        </div>
      }
    >
      <WorkspaceGate>
        {!d ? (
          <p className='py-16 text-center text-muted-foreground'>{q.isError ? '加载失败，稍后自动重试' : '加载中…'}</p>
        ) : (
          <div className='space-y-4'>
            {d.system && <DiagnosticsBanner system={d.system} />}
            <OverviewCards d={d} />
            <TrendChart series={d.series} />
            <EntityTable providers={d.providers} models={d.models} dim={dim} onDim={setDim} />
            {d.system && <SystemSection system={d.system} />}
          </div>
        )}
      </WorkspaceGate>
    </PageShell>
  )
}
