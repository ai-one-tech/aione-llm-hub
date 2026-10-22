import { createFileRoute } from '@tanstack/react-router'
import { EvalTasks } from '@/features/eval-tasks'

export const Route = createFileRoute('/_authenticated/eval-tasks/')({
  component: EvalTasks,
})
