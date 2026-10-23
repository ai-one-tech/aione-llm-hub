import { type QueryClient } from '@tanstack/react-query'
import { setupApi } from '@/api/client'
import type { SetupStatus } from '@/api/types'

// 初始化完成是单向的（不会回到未初始化），一旦确认即可免去后续导航的状态请求。
let initialized = false

export function markSetupRequired() {
  initialized = false
}

export function markSetupDone() {
  initialized = true
}

/**
 * 路由守卫使用：返回是否已完成初始化。
 * 状态接口不可用（如旧版后端无此接口、网络错误）时按已初始化处理，不阻塞正常使用。
 */
export async function isInitialized(queryClient: QueryClient): Promise<boolean> {
  if (initialized) return true
  try {
    const s: SetupStatus = await queryClient.fetchQuery({
      queryKey: ['setup', 'status'],
      queryFn: setupApi.status,
      staleTime: 0,
    })
    initialized = s.initialized
    return s.initialized
  } catch {
    return true
  }
}
