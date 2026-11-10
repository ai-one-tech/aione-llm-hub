import { describe, expect, it } from 'vitest'
import { fmtBytes, fmtMs, fmtPercent, fmtRate, fmtUptime } from './format'

describe('实时监控格式化', () => {
  it('无样本显示 —，而不是 0', () => {
    expect(fmtRate(null)).toBe('—')
    expect(fmtMs(null)).toBe('—')
    expect(fmtPercent(null)).toBe('—')
    expect(fmtBytes(null)).toBe('—')
  })
  it('比率与耗时', () => {
    expect(fmtRate(0.05)).toBe('5.0%')
    expect(fmtRate(0)).toBe('0.0%')
    expect(fmtMs(850)).toBe('850 ms')
    expect(fmtMs(1500)).toBe('1.50 s')
  })
  it('字节与运行时长', () => {
    expect(fmtBytes(512)).toBe('512 B')
    expect(fmtBytes(1536)).toBe('1.5 KB')
    expect(fmtUptime(45)).toBe('45 秒')
    expect(fmtUptime(3700)).toBe('1 小时 1 分')
    expect(fmtUptime(90000)).toBe('1 天 1 小时')
  })
})
