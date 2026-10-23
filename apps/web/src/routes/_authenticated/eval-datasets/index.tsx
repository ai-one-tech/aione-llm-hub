import { createFileRoute } from '@tanstack/react-router'
import { EvalDatasets } from '@/features/eval-datasets'

export const Route = createFileRoute('/_authenticated/eval-datasets/')({
  component: EvalDatasets,
})
