import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { render } from 'vitest-browser-react'
import { userEvent } from 'vitest/browser'
import { defaultSetupValues } from '../schema'
import { ProgressStep } from './progress-step'

const initialize = vi.fn()
const status = vi.fn()
vi.mock('@/api/client', () => ({
  setupApi: { initialize: (...a: unknown[]) => initialize(...a), status: () => status() },
}))

const values = { ...defaultSetupValues({ localDatabaseAvailable: true, sessionSecret: '' }), adminPassword: 'password123', confirmPassword: 'password123' }
const st = (over: object) => ({ initialized: false, state: 'running', phase: '', message: '', migrationApplied: 0, migrationTotal: 0, ...over })

describe('ProgressStep', () => {
  beforeEach(() => {
    initialize.mockReset().mockResolvedValue(st({}))
    status.mockReset()
  })
  afterEach(() => vi.useRealTimers())

  it('展示迁移进度，完成后回调 onDone', async () => {
    status
      .mockResolvedValueOnce(st({ phase: 'migrating', migrationApplied: 3, migrationTotal: 14 }))
      .mockResolvedValue(st({ initialized: true, state: 'done' }))
    const onDone = vi.fn()
    const { getByText } = await render(<ProgressStep values={values} onBack={vi.fn()} onDone={onDone} />)
    await expect.element(getByText('3 / 14')).toBeVisible()
    await vi.waitFor(() => expect(onDone).toHaveBeenCalledOnce(), { timeout: 4000 })
  })

  it('失败时显示原因并可返回修改', async () => {
    status.mockResolvedValue(st({ state: 'failed', phase: 'migrating', message: '迁移失败：boom' }))
    const onBack = vi.fn()
    const { getByRole, getByText } = await render(<ProgressStep values={values} onBack={onBack} onDone={vi.fn()} />)
    await expect.element(getByText('迁移失败：boom')).toBeVisible()
    await userEvent.click(getByRole('button', { name: '返回修改' }))
    expect(onBack).toHaveBeenCalledOnce()
  })
})
