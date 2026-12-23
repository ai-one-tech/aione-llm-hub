import { z } from 'zod'
import { createFileRoute } from '@tanstack/react-router'
import { Dashboard } from '@/features/dashboard'

// 排行维度与时间范围存在 URL 中：跳转请求日志后「返回」可恢复，点左侧菜单（无参数）则重置
export const Route = createFileRoute('/_authenticated/dashboard/')({
  validateSearch: z.object({
    dim: z.enum(['scene', 'version', 'model', 'apiKey', 'clientIp']).optional().catch(undefined),
    days: z.union([z.string(), z.number()]).transform(String).pipe(z.enum(['today', 'yesterday', '7', '14', '30'])).optional().catch(undefined),
  }),
  component: Dashboard,
})
