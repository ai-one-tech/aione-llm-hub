import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { Setup } from './index'

const status = vi.fn()
vi.mock('@/api/client', () => ({ setupApi: { status: () => status(), testDatabase: vi.fn(), initialize: vi.fn() } }))
vi.mock('@tanstack/react-router', async (orig) => ({
  ...(await orig<typeof import('@tanstack/react-router')>()),
  useNavigate: () => vi.fn(),
}))

const renderSetup = () =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <Setup />
    </QueryClientProvider>
  )

describe('Setup 向导第一步', () => {
  beforeEach(() => status.mockReset())

  it('本地数据库不可用时置灰并说明原因，远程字段切换', async () => {
    status.mockResolvedValue({ initialized: false, localDatabaseAvailable: false, tokenRequired: false })
    const { getByRole, getByText, getByLabelText } = await renderSetup()
    await expect.element(getByText(/未提供内置数据库/)).toBeVisible()
    await expect.element(getByRole('radio', { name: /本地数据库/ })).toBeDisabled()
    await userEvent.click(getByRole('radio', { name: /远程数据库/ }))
    await expect.element(getByLabelText(/地址/)).toBeVisible()
  })

  it('选择本地数据库时不展示连接字段；密码不一致时不允许下一步', async () => {
    status.mockResolvedValue({ initialized: false, localDatabaseAvailable: true, tokenRequired: false })
    const { getByRole, getByLabelText, getByText } = await renderSetup()
    await expect.element(getByRole('radio', { name: /本地数据库/ })).toBeChecked()
    expect(document.body.textContent).not.toContain('SSL 模式')
    await userEvent.fill(getByLabelText('密码', { exact: true }), 'password123')
    await userEvent.fill(getByLabelText('确认密码'), 'different123')
    await userEvent.click(getByRole('button', { name: '下一步' }))
    await expect.element(getByText('两次输入的密码不一致')).toBeVisible()
  })

  it('完整流程过程中不写入浏览器存储', () => {
    expect(localStorage.length).toBe(0)
    expect(sessionStorage.length).toBe(0)
  })
})
