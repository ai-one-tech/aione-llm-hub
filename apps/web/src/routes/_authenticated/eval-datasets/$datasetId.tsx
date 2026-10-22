import { createFileRoute } from '@tanstack/react-router'
import { EvalDatasetDetail } from '@/features/eval-datasets/detail'

export const Route = createFileRoute('/_authenticated/eval-datasets/$datasetId')({
  component: function EvalDatasetDetailRoute() {
    const { datasetId } = Route.useParams()
    return <EvalDatasetDetail datasetId={Number(datasetId)} />
  },
})
