import { createFileRoute } from '@tanstack/react-router'
import { CallLogs } from '@/features/call-logs'

export const Route = createFileRoute('/_authenticated/call-logs/')({
  component: CallLogs,
})
