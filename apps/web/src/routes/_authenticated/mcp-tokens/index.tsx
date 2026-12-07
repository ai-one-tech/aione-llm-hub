import { createFileRoute } from '@tanstack/react-router'
import { McpTokens } from '@/features/mcp-tokens'

export const Route = createFileRoute('/_authenticated/mcp-tokens/')({
  component: McpTokens,
})
