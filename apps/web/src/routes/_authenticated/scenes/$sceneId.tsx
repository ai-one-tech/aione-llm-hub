import { createFileRoute } from '@tanstack/react-router'
import { SceneDetail } from '@/features/scenes/detail'

export const Route = createFileRoute('/_authenticated/scenes/$sceneId')({
  component: function SceneDetailRoute() {
    const { sceneId } = Route.useParams()
    return <SceneDetail sceneId={Number(sceneId)} />
  },
})
