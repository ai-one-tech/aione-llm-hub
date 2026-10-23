import axios from 'axios'
import { useWorkspaceStore } from '@/stores/workspace-store'

// 开发环境由 Vite 代理 /api 到后端；Cookie 会话需要 withCredentials。
export const http = axios.create({ baseURL: '', withCredentials: true })

// 工作空间级接口通过 X-Workspace-Id 指定上下文；其余接口忽略该头。
http.interceptors.request.use((config) => {
  const id = useWorkspaceStore.getState().workspaceId
  if (id != null) config.headers.set('X-Workspace-Id', String(id))
  return config
})
