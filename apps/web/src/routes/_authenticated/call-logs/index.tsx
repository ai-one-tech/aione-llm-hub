import { z } from 'zod'
import { createFileRoute } from '@tanstack/react-router'
import { CallLogs } from '@/features/call-logs'

// URL 中纯数字的参数会被解析成 number，统一收敛为 string
const str = z.union([z.string(), z.number()]).transform(String).optional()

export const Route = createFileRoute('/_authenticated/call-logs/')({
  // 从「调试台」「用量统计」等入口跳转时带入筛选条件，进入即按其查询
  validateSearch: z.object({
    traceId: str,
    sceneCode: str,
    versionId: str,
    modelId: str,
    apiKeyId: str,
    clientIp: str,
    status: str,
    from: str, // datetime-local：yyyy-MM-ddTHH:mm
    to: str,
  }),
  component: function CallLogsRoute() {
    const search = Route.useSearch()
    // key 保证筛选参数变化时重新初始化
    return <CallLogs key={JSON.stringify(search)} initial={search} />
  },
})
