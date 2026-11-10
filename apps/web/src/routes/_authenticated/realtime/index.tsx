import { createFileRoute } from '@tanstack/react-router'
import { Realtime } from '@/features/realtime'

export const Route = createFileRoute('/_authenticated/realtime/')({
  component: Realtime,
})
