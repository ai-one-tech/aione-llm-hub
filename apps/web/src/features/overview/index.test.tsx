import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { useAuthStore } from '@/stores/auth-store'
import { Overview } from './index'

vi.mock('@/hooks/use-workspace', () => ({ useCurrentWorkspace: () => null }))
vi.mock('@/components/page-shell', () => ({ PageShell: ({ children }: { children: React.ReactNode }) => <div>{children}</div> }))
vi.mock('@tanstack/react-router', async (orig) => ({
  ...(await orig<typeof import('@tanstack/react-router')>()),
  Link: ({ to, children, ...rest }: { to: string; children: React.ReactNode }) => (
    <a href={to} {...rest}>{children}</a>
  ),
}))

const setUser = (isSuper: boolean) =>
  useAuthStore.getState().auth.setUser({ username: 'u', isSuper })

describe('总览页', () => {
  beforeEach(() => setUser(false))

  it('节点链接指向对应页面，无工作空间时显示未选择', async () => {
    const { getByRole, getByText } = await render(<Overview />)
    await expect.element(getByText('未选择')).toBeVisible()
    await expect.element(getByRole('link', { name: /场景/ })).toHaveAttribute('href', '/scenes')
    await expect.element(getByRole('link', { name: /请求日志/ })).toHaveAttribute('href', '/call-logs')
    await expect.element(getByRole('link', { name: /用量统计/ })).toHaveAttribute('href', '/dashboard')
    await expect.element(getByRole('link', { name: /MCP 令牌/ })).toHaveAttribute('href', '/mcp-tokens')
  })

  it('说明性节点不是链接；普通管理员看不到用户节点', async () => {
    const { getByText } = await render(<Overview />)
    await expect.element(getByText('业务系统（调用方）')).toBeVisible()
    expect(document.querySelector('[data-node="caller"] a')).toBeNull()
    expect(document.querySelector('[data-node="users"]')).toBeNull()
    await expect.element(getByText('普通管理员')).toBeVisible()
  })

  it('超级管理员可见用户节点', async () => {
    setUser(true)
    await render(<Overview />)
    expect(document.querySelector('[data-node="users"] a')?.getAttribute('href')).toBe('/users')
  })
})
