import { useQuery } from '@tanstack/react-query'
import { usageApi } from '@/api/client'
import { useWorkspaceId } from '@/hooks/use-workspace'

export const REALTIME_INTERVAL_MS = 5000

/**
 * 实时指标轮询：
 * - queryKey 含工作空间，切换空间后不会展示上一个空间的数据（不使用 keepPreviousData）
 * - 标签页在后台时不轮询，回到前台立即刷新；离开页面（组件卸载）即停止
 * - 失败时保留同一空间上一次成功的数据，由调用方根据 isError 提示“连接异常”
 */
export function useRealtime(paused: boolean) {
  const ws = useWorkspaceId()
  return useQuery({
    queryKey: ['usage-realtime', ws],
    queryFn: usageApi.realtime,
    enabled: ws != null,
    refetchInterval: paused ? false : REALTIME_INTERVAL_MS,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
    staleTime: 0,
    retry: false,
  })
}
