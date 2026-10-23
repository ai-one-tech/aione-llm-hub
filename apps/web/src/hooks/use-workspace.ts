import { useQuery } from '@tanstack/react-query'
import { workspaceApi } from '@/api/client'
import { useWorkspaceStore } from '@/stores/workspace-store'

export const workspacesKey = ['workspaces'] as const

export function useWorkspaces() {
  return useQuery({ queryKey: workspacesKey, queryFn: workspaceApi.list })
}

/** 当前工作空间 ID；用于工作空间级查询的 key，切换后自动重新请求。 */
export function useWorkspaceId() {
  return useWorkspaceStore((s) => s.workspaceId)
}

export function useCurrentWorkspace() {
  const id = useWorkspaceId()
  const { data } = useWorkspaces()
  return data?.find((w) => w.id === id) ?? null
}
