import { describe, expect, it } from 'vitest'
import { fmtCost, parsePrice } from './format'

describe('fmtCost', () => {
  it('formats by magnitude', () => {
    expect(fmtCost(0)).toBe('0')
    expect(fmtCost(undefined)).toBe('0')
    expect(fmtCost(12.345)).toBe('12.35')
    expect(fmtCost(0.0216)).toBe('0.0216')
    expect(fmtCost(0.00001)).toBe('0.00001')
  })
})

describe('parsePrice', () => {
  it('empty string means null (same as input price)', () => {
    expect(parsePrice('')).toBeNull()
    expect(parsePrice(' ')).toBeNull()
    expect(parsePrice('1.5')).toBe(1.5)
    expect(parsePrice('0')).toBe(0)
  })
})
