import { z } from 'zod'
import { createFileRoute } from '@tanstack/react-router'
import { Playground } from '@/features/playground'

export const Route = createFileRoute('/_authenticated/playground/')({
  // fromLog：从「调用详情」的「去测试」跳转，按该日志的请求新建会话并自动填充
  // scene：从「场景」列表的「测试」入口跳转时带入，自动选中该场景
  validateSearch: z.object({ scene: z.string().optional(), fromLog: z.coerce.number().optional() }),
  component: function PlaygroundRoute() {
    const { scene, fromLog } = Route.useSearch()
    return <Playground key={`${scene ?? ''}:${fromLog ?? ''}`} scene={scene} fromLog={fromLog} />
  },
})
