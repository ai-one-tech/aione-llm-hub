import { createFileRoute } from '@tanstack/react-router'
import { EvalTaskDetail } from '@/features/eval-tasks/detail'

export const Route = createFileRoute('/_authenticated/eval-tasks/$taskId')({
  component: function EvalTaskDetailRoute() {
    const { taskId } = Route.useParams()
    return <EvalTaskDetail taskId={Number(taskId)} />
  },
})
