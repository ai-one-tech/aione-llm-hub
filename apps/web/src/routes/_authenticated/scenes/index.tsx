import { createFileRoute } from '@tanstack/react-router'
import { Scenes } from '@/features/scenes'

export const Route = createFileRoute('/_authenticated/scenes/')({
  component: Scenes,
})
