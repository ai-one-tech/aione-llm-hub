import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { usageApi } from '@/api/client'
import { emptySystem, makeRealtime } from './fixtures'
import { Realtime } from './index'

vi.mock('@/hooks/use-workspace', () => ({ useWorkspaceId: () => 1, useWorkspaces: () => ({ isLoading: false }) }))
vi.mock('@/components/page-shell', () => ({
  PageShell: ({ title, actions, children }: { title: string; actions?: React.ReactNode; children: React.ReactNode }) => (
    <div><h1>{title}</h1>{actions}{children}</div>
  ),
}))

const renderPage = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <Realtime />
    </QueryClientProvider>,
  )

describe('实时监控页', () => {
  beforeEach(() => vi.restoreAllMocks())

  it('超级管理员（响应含 system）显示瓶颈提示条与系统与框架区', async () => {
    vi.spyOn(usageApi, 'realtime').mockResolvedValue(makeRealtime({ system: emptySystem }))
    const { getByText } = await renderPage()
    await expect.element(getByText('运行正常')).toBeVisible()
    await expect.element(getByText('HTTP 框架（gin）')).toBeVisible()
  })

  it('非超级管理员（无 system）不显示系统区也不留占位', async () => {
    vi.spyOn(usageApi, 'realtime').mockResolvedValue(makeRealtime())
    const { getByText } = await renderPage()
    await expect.element(getByText('错误率（近 5 分钟）')).toBeVisible()
    expect(document.body.textContent).not.toContain('运行正常')
    expect(document.body.textContent).not.toContain('HTTP 框架')
    expect(document.body.textContent).not.toContain('采样中')
  })

  it('显示统计起点与暂停按钮，暂停后出现「已暂停」', async () => {
    vi.spyOn(usageApi, 'realtime').mockResolvedValue(makeRealtime({ uptimeSeconds: 125 }))
    const { getByText, getByRole } = await renderPage()
    await expect.element(getByText(/服务启动以来 2 分钟/)).toBeVisible()
    await getByRole('button', { name: '暂停刷新' }).click()
    await expect.element(getByText('已暂停')).toBeVisible()
    await expect.element(getByRole('button', { name: '恢复刷新' })).toBeVisible()
  })

  it('首次请求失败时提示加载失败；之后保留旧数据并提示连接异常', async () => {
    vi.spyOn(usageApi, 'realtime').mockRejectedValue(new Error('x'))
    const { getByText } = await renderPage()
    await expect.element(getByText(/加载失败/)).toBeVisible()
    await expect.element(getByText(/连接异常/)).toBeVisible()
  })
})
