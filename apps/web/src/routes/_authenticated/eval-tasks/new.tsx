import { z } from 'zod'
import { createFileRoute } from '@tanstack/react-router'
import { EvalTaskCreate } from '@/features/eval-tasks/create'

export const Route = createFileRoute('/_authenticated/eval-tasks/new')({
  validateSearch: z.object({ datasetId: z.number().optional() }),
  component: function EvalTaskCreateRoute() {
    const { datasetId } = Route.useSearch()
    return <EvalTaskCreate datasetId={datasetId} />
  },
})
