import { z } from 'zod'
import { createFileRoute } from '@tanstack/react-router'
import { Playground } from '@/features/playground'

export const Route = createFileRoute('/_authenticated/playground/')({
  // scene：从「Scene 场景」列表的「测试」入口跳转时带入，自动选中该场景
  validateSearch: z.object({ scene: z.string().optional() }),
  component: function PlaygroundRoute() {
    const { scene } = Route.useSearch()
    return <Playground key={scene ?? ''} scene={scene} />
  },
})
