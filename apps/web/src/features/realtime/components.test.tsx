import { describe, expect, it } from 'vitest'
import type { RealtimeAlert } from '@/api/types'
import { render } from 'vitest-browser-react'
import { DiagnosticsBanner } from './diagnostics-banner'
import { EntityTable } from './entity-table'
import { emptySystem, emptyWindow, makeRealtime } from './fixtures'
import { OverviewCards } from './overview-cards'
import { SystemSection } from './system-section'
import { TrendChart } from './trend-chart'

describe('指标卡', () => {
  it('无调用时错误率与延迟显示 —，并发与 QPS 为 0', async () => {
    const { getByText } = await render(<OverviewCards d={makeRealtime()} />)
    await expect.element(getByText('当前并发')).toBeVisible()
    expect(document.body.textContent).toContain('—')
    expect(document.body.textContent).toContain('0.00')
  })

  it('有数据时渲染窗口调用数、错误率与降级占比', async () => {
    const w5 = { ...emptyWindow, calls: 200, failCount: 10, interrupted: 5, errorRate: 0.05, fallbackCount: 8, fallbackRate: 0.04, p50Ms: 120, p95Ms: 1500, p99Ms: 2500 }
    const d = makeRealtime({ inflight: 3, qps: 12.34, todayCalls: 5678, w5, w1: { ...emptyWindow, calls: 30 }, w15: { ...w5, calls: 900 } })
    await render(<OverviewCards d={d} />)
    const text = document.body.textContent ?? ''
    for (const s of ['12.34', '5,678', '5.0%', '4.0%', '失败 10 次', '1.50 s', '120 ms', '900']) expect(text).toContain(s)
  })
})

describe('趋势图', () => {
  it('近 60 分钟没有任何调用时显示空状态', async () => {
    const { getByText } = await render(<TrendChart series={makeRealtime().series} />)
    await expect.element(getByText('暂无实时调用')).toBeVisible()
  })
})

describe('供应商/模型状态表', () => {
  const rows = [
    { id: 1, name: 'OpenAI', desc: '', inflight: 2, calls5m: 50, errorRate: 0.4, p95Ms: 900, abnormal: true },
    { id: 2, name: 'Azure', desc: '', inflight: 0, calls5m: 3, errorRate: null, p95Ms: null, abnormal: false },
  ]
  it('异常项高亮并带「异常」标记', async () => {
    await render(<EntityTable providers={rows} models={[]} dim='provider' onDim={() => {}} />)
    expect(document.querySelector('tr[data-abnormal="true"]')?.textContent).toContain('OpenAI')
    expect(document.querySelector('tr[data-abnormal="true"]')?.textContent).toContain('异常')
    expect(document.querySelector('tr[data-abnormal="false"]')?.textContent).toContain('—')
  })
  it('无调用显示空提示', async () => {
    const { getByText } = await render(<EntityTable providers={[]} models={[]} dim='model' onDim={() => {}} />)
    await expect.element(getByText('近 5 分钟暂无调用')).toBeVisible()
  })
})

describe('瓶颈提示条', () => {
  it('没有提示时显示「运行正常」', async () => {
    const { getByText } = await render(<DiagnosticsBanner system={emptySystem} />)
    await expect.element(getByText('运行正常')).toBeVisible()
  })
  it('尚无采样时显示采样中', async () => {
    const { getByText } = await render(<DiagnosticsBanner system={{ ...emptySystem, sampledAtMs: 0 }} />)
    await expect.element(getByText('系统指标采样中')).toBeVisible()
  })
  it('展示级别、当前值与阈值', async () => {
    const alerts: RealtimeAlert[] = [
      { rule: 'cpu_high', level: 'warning', metric: 'CPU 使用率', value: 91, threshold: 85, unit: '%', advice: '检查热点', sinceMs: 1 },
      { rule: 'db_pool', level: 'critical', metric: '数据库连接池使用率', value: 100, threshold: 90, unit: '%', advice: '调大连接数', sinceMs: 1 },
    ]
    await render(<DiagnosticsBanner system={{ ...emptySystem, alerts }} />)
    expect(document.querySelector('[data-rule="cpu_high"]')?.textContent).toContain('当前 91%（阈值 85%）')
    expect(document.querySelector('[data-rule="db_pool"]')?.getAttribute('data-level')).toBe('critical')
    expect(document.querySelector('[data-rule="db_pool"]')?.textContent).toContain('严重')
  })
})

describe('系统与框架', () => {
  it('渲染主机、运行时、HTTP 路由组、连接池与日志队列', async () => {
    await render(<SystemSection system={emptySystem} />)
    const text = document.body.textContent ?? ''
    for (const s of ['主机 / 容器', 'Go 运行时', 'HTTP 框架（gin）', '数据库连接池', '调用日志队列', '网关调用 /v1/*', '/v1/chat/completions', '1 小时 1 分']) expect(text).toContain(s)
  })
  it('命中诊断规则的行高亮；队列使用率告警时警示', async () => {
    const alerts: RealtimeAlert[] = [{ rule: 'log_queue', level: 'warning', metric: 'q', value: 90, threshold: 80, unit: '%', advice: '', sinceMs: 1 }]
    await render(<SystemSection system={{ ...emptySystem, logQueue: { len: 9000, cap: 10000, written: 1, dropped: 0, failed: 0 }, alerts }} />)
    expect(document.querySelector('[data-warn="true"]')?.textContent).toContain('90.0%')
    expect(document.querySelectorAll('[data-warn="true"]').length).toBe(1)
  })
  it('平台不支持的指标显示 —', async () => {
    const host = { ...emptySystem.host, load1: null, load5: null, load15: null, cpuPercent: null, cpuBasis: '' as const }
    await render(<SystemSection system={{ ...emptySystem, host }} />)
    expect(document.body.textContent).toContain('— / — / —')
  })
})
