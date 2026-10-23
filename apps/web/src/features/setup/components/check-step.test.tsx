import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { defaultSetupValues } from '../schema'
import { CheckStep } from './check-step'

const testDatabase = vi.fn()
vi.mock('@/api/client', () => ({ setupApi: { testDatabase: (...a: unknown[]) => testDatabase(...a) } }))

const values = { ...defaultSetupValues({ localDatabaseAvailable: true, sessionSecret: '' }), token: 'tok', adminPassword: 'password123', confirmPassword: 'password123' }

describe('CheckStep', () => {
  beforeEach(() => testDatabase.mockReset())

  it('全部通过时可开始初始化，并携带令牌', async () => {
    testDatabase.mockResolvedValue({ ok: true, checks: [{ name: 'connection', status: 'pass', message: '连接并认证成功' }] })
    const onStart = vi.fn()
    const { getByRole, getByText } = await render(<CheckStep values={values} onBack={vi.fn()} onStart={onStart} />)
    await expect.element(getByText('连接并认证成功')).toBeVisible()
    await userEvent.click(getByRole('button', { name: '开始初始化' }))
    expect(onStart).toHaveBeenCalledOnce()
    expect(testDatabase).toHaveBeenCalledWith({ dbType: 'local' }, 'tok')
  })

  it('存在失败项时不可开始初始化，可重新检测', async () => {
    testDatabase.mockResolvedValue({ ok: false, checks: [{ name: 'role', status: 'fail', message: '该账号是超级用户' }] })
    const { getByRole, getByText } = await render(<CheckStep values={values} onBack={vi.fn()} onStart={vi.fn()} />)
    await expect.element(getByText('该账号是超级用户')).toBeVisible()
    await expect.element(getByRole('button', { name: '开始初始化' })).toBeDisabled()
    await userEvent.click(getByRole('button', { name: '重新检测' }))
    expect(testDatabase).toHaveBeenCalledTimes(2)
  })

  it('请求被拒绝（如限流）时展示原因', async () => {
    testDatabase.mockRejectedValue(new Error('boom'))
    const { getByText } = await render(<CheckStep values={values} onBack={vi.fn()} onStart={vi.fn()} />)
    await expect.element(getByText('操作失败，请重试')).toBeVisible()
  })

  it('目标库已初始化时必须先选择：跳过可直接继续，清空需输入库名确认', async () => {
    testDatabase.mockResolvedValue({
      ok: true,
      existingData: true,
      migrationDirty: false,
      databaseName: 'hub',
      checks: [{ name: 'state', status: 'warn', message: '数据库已初始化' }],
    })
    const onStart = vi.fn()
    const { getByRole, getByLabelText } = await render(<CheckStep values={values} onBack={vi.fn()} onStart={onStart} />)
    // 未选择时文案为「下一步」且不可点击；不应再显示「开始初始化」
    await expect.element(getByRole('button', { name: '下一步' })).toBeDisabled()

    await userEvent.click(getByRole('radio', { name: /跳过数据库初始化/ }))
    await userEvent.click(getByRole('button', { name: '跳过并继续' }))
    expect(onStart).toHaveBeenLastCalledWith('skip', undefined)

    await userEvent.click(getByRole('radio', { name: /清空所有数据/ }))
    await expect.element(getByRole('button', { name: '清空并重新初始化' })).toBeDisabled()
    await userEvent.fill(getByLabelText(/请输入数据库名/), 'wrong')
    await expect.element(getByRole('button', { name: '清空并重新初始化' })).toBeDisabled()
    await userEvent.fill(getByLabelText(/请输入数据库名/), 'hub')
    await userEvent.click(getByRole('button', { name: '清空并重新初始化' }))
    expect(onStart).toHaveBeenLastCalledWith('reset', 'hub')
  })

  it('迁移处于 dirty 时不允许跳过', async () => {
    testDatabase.mockResolvedValue({ ok: true, existingData: true, migrationDirty: true, databaseName: 'hub', checks: [] })
    const { getByRole } = await render(<CheckStep values={values} onBack={vi.fn()} onStart={vi.fn()} />)
    await expect.element(getByRole('radio', { name: /跳过数据库初始化/ })).toBeDisabled()
  })
})
