import { createFileRoute } from '@tanstack/react-router'
import { InvitationAccept } from '@/features/invitations'

export const Route = createFileRoute('/invitations/$token')({
  component: InvitationAccept,
})
