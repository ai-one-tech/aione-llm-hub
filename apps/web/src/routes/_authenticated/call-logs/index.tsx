import { z } from 'zod'
import { createFileRoute } from '@tanstack/react-router'
import { CallLogs } from '@/features/call-logs'

export const Route = createFileRoute('/_authenticated/call-logs/')({
  // traceId：从「场景测试」等入口跳转时带入，用于直接定位该次调用
  validateSearch: z.object({ traceId: z.string().optional() }),
  component: function CallLogsRoute() {
    const { traceId } = Route.useSearch()
    return <CallLogs key={traceId ?? ''} traceId={traceId} />
  },
})
