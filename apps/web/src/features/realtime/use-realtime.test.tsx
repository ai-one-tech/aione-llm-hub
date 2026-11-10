import type { ReactNode } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { renderHook } from 'vitest-browser-react'
import { usageApi } from '@/api/client'
import { makeRealtime } from './fixtures'
import { REALTIME_INTERVAL_MS, useRealtime } from './use-realtime'

let wsId: number | null = 1
vi.mock('@/hooks/use-workspace', () => ({ useWorkspaceId: () => wsId }))

const mkWrapper = (qc: QueryClient) => ({ children }: { children: ReactNode }) => (
  <QueryClientProvider client={qc}>{children}</QueryClientProvider>
)

describe('useRealtime 轮询', () => {
  let qc: QueryClient
  let spy: ReturnType<typeof vi.spyOn>
  beforeEach(() => {
    vi.useFakeTimers()
    wsId = 1
    qc = new QueryClient()
    spy = vi.spyOn(usageApi, 'realtime').mockResolvedValue(makeRealtime({ inflight: 1 }))
  })
  afterEach(() => {
    vi.useRealTimers()
    spy.mockRestore()
  })

  it('每 5 秒刷新一次；暂停后不再请求，恢复后继续', async () => {
    const { rerender } = await renderHook((props?: { paused: boolean }) => useRealtime(props?.paused ?? false), {
      wrapper: mkWrapper(qc), initialProps: { paused: false },
    })
    await vi.advanceTimersByTimeAsync(0)
    expect(spy).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(REALTIME_INTERVAL_MS)
    expect(spy).toHaveBeenCalledTimes(2)
    await rerender({ paused: true })
    await vi.advanceTimersByTimeAsync(REALTIME_INTERVAL_MS * 3)
    expect(spy).toHaveBeenCalledTimes(2)
    await rerender({ paused: false })
    await vi.advanceTimersByTimeAsync(REALTIME_INTERVAL_MS)
    expect(spy.mock.calls.length).toBeGreaterThanOrEqual(3)
  })

  it('后台标签页不轮询（配置了 refetchIntervalInBackground=false）', async () => {
    await renderHook(() => useRealtime(false), { wrapper: mkWrapper(qc) })
    await vi.advanceTimersByTimeAsync(0)
    const opts = qc.getQueryCache().find({ queryKey: ['usage-realtime', 1] })?.observers[0]?.options
    expect(opts?.refetchIntervalInBackground).toBe(false)
    expect(opts?.refetchOnWindowFocus).toBe(true)
  })

  it('切换工作空间后立即重新加载，不展示上一个空间的数据', async () => {
    const { result, rerender } = await renderHook(() => useRealtime(false), { wrapper: mkWrapper(qc) })
    await vi.advanceTimersByTimeAsync(0)
    expect(result.current.data?.inflight).toBe(1)
    spy.mockImplementation(() => new Promise(() => {})) // 新空间的请求尚未返回
    wsId = 2
    await rerender()
    expect(result.current.data).toBeUndefined()
  })

  it('未选择工作空间时不请求', async () => {
    wsId = null
    await renderHook(() => useRealtime(false), { wrapper: mkWrapper(qc) })
    await vi.advanceTimersByTimeAsync(REALTIME_INTERVAL_MS * 2)
    expect(spy).not.toHaveBeenCalled()
  })
})

describe('useRealtime 失败处理', () => {
  it('请求失败时保留上一次成功的数据并标记错误，恢复后清除错误', async () => {
    wsId = 1
    const qc = new QueryClient()
    const spy = vi.spyOn(usageApi, 'realtime').mockResolvedValue(makeRealtime({ inflight: 1 }))
    // 渲染期间读取 isError/data：TanStack Query 只追踪渲染中访问过的字段
    const { result } = await renderHook(
      () => {
        const q = useRealtime(true)
        return { isError: q.isError, data: q.data, refetch: q.refetch }
      },
      { wrapper: mkWrapper(qc) },
    )
    await vi.waitFor(() => expect(result.current.data?.inflight).toBe(1))

    spy.mockRejectedValue(new Error('boom'))
    await result.current.refetch()
    await vi.waitFor(() => expect(result.current.isError).toBe(true))
    expect(result.current.data?.inflight).toBe(1) // 保留旧数据

    spy.mockResolvedValue(makeRealtime({ inflight: 5 }))
    await result.current.refetch()
    await vi.waitFor(() => expect(result.current.data?.inflight).toBe(5))
    expect(result.current.isError).toBe(false)
    spy.mockRestore()
  })
})
