import { create } from 'zustand'
import { persist } from 'zustand/middleware'

interface WorkspaceState {
  workspaceId: number | null
  setWorkspaceId: (id: number | null) => void
}

// 当前工作空间写入 localStorage，刷新后保持；请求时由 http 拦截器注入 X-Workspace-Id。
export const useWorkspaceStore = create<WorkspaceState>()(
  persist(
    (set) => ({
      workspaceId: null,
      setWorkspaceId: (workspaceId) => set({ workspaceId }),
    }),
    { name: 'aione.workspace' }
  )
)
