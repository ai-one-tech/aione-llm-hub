import { AlertTriangle, CheckCircle2, Loader2, OctagonAlert } from 'lucide-react'
import type { RealtimeSystem } from '@/api/types'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'

const num = (v: number, unit: string) => `${Number.isInteger(v) ? v : Number(v.toFixed(2))}${unit}`

/** 性能瓶颈提示条：按严重级别排序展示；无提示显示“运行正常”。仅超级管理员（响应含 system）渲染。 */
export function DiagnosticsBanner({ system }: { system: RealtimeSystem }) {
  if (system.sampledAtMs === 0) {
    return (
      <Alert>
        <Loader2 className='size-4 animate-spin' />
        <AlertTitle>系统指标采样中</AlertTitle>
        <AlertDescription>服务刚启动，几秒后显示主机与框架负载及瓶颈诊断。</AlertDescription>
      </Alert>
    )
  }
  if (system.alerts.length === 0) {
    return (
      <Alert>
        <CheckCircle2 className='size-4 text-emerald-600' />
        <AlertTitle>运行正常</AlertTitle>
        <AlertDescription>未发现性能瓶颈迹象（诊断阈值可在「系统设置 → 监控诊断」调整）。</AlertDescription>
      </Alert>
    )
  }
  return (
    <div className='space-y-2'>
      {system.alerts.map((a) => {
        const critical = a.level === 'critical'
        return (
          <Alert key={a.rule} variant={critical ? 'destructive' : 'default'} data-rule={a.rule} data-level={a.level}>
            {critical ? <OctagonAlert className='size-4' /> : <AlertTriangle className='size-4 text-amber-600' />}
            <AlertTitle className='flex items-center gap-2'>
              {a.metric}
              <Badge variant={critical ? 'destructive' : 'secondary'}>{critical ? '严重' : '警告'}</Badge>
            </AlertTitle>
            <AlertDescription>
              当前 {num(a.value, a.unit)}（阈值 {num(a.threshold, a.unit)}）。{a.advice}
            </AlertDescription>
          </Alert>
        )
      })}
    </div>
  )
}
