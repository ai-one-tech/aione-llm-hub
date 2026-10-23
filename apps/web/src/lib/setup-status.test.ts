import { beforeEach, describe, expect, it, vi } from 'vitest'
import { AxiosError, type AxiosResponse } from 'axios'
import { QueryClient } from '@tanstack/react-query'

const status = vi.fn()
vi.mock('@/api/client', () => ({ setupApi: { status: () => status() } }))

import { isSetupRequired } from './handle-server-error'
import { isInitialized, markSetupRequired } from './setup-status'

function axiosErr(statusCode: number, data: unknown) {
  return new AxiosError('x', undefined, undefined, undefined, { status: statusCode, data } as AxiosResponse)
}

describe('isSetupRequired', () => {
  it('仅 503 + SETUP_REQUIRED 为真', () => {
    expect(isSetupRequired(axiosErr(503, { code: 'SETUP_REQUIRED' }))).toBe(true)
    expect(isSetupRequired(axiosErr(503, { code: 'other' }))).toBe(false)
    expect(isSetupRequired(axiosErr(401, { code: 'SETUP_REQUIRED' }))).toBe(false)
    expect(isSetupRequired(new Error('x'))).toBe(false)
  })
})

describe('isInitialized', () => {
  beforeEach(() => {
    status.mockReset()
    markSetupRequired()
  })

  it('未初始化返回 false，已初始化后缓存结果不再请求', async () => {
    status.mockResolvedValueOnce({ initialized: false })
    const qc = new QueryClient()
    expect(await isInitialized(qc)).toBe(false)
    status.mockResolvedValueOnce({ initialized: true })
    expect(await isInitialized(qc)).toBe(true)
    expect(await isInitialized(qc)).toBe(true)
    expect(status).toHaveBeenCalledTimes(2)
  })

  it('状态接口不可用时按已初始化处理，不阻塞正常使用', async () => {
    status.mockRejectedValueOnce(new Error('404'))
    expect(await isInitialized(new QueryClient())).toBe(true)
  })
})
