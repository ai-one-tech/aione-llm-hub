import type { Realtime, RealtimeSystem, RealtimeWindow } from '@/api/types'

export const emptyWindow: RealtimeWindow = {
  calls: 0, failCount: 0, interrupted: 0, fallbackCount: 0, promptTokens: 0, completionTokens: 0,
  errorRate: null, fallbackRate: null, p50Ms: null, p95Ms: null, p99Ms: null, ttfbP50Ms: null, ttfbP95Ms: null,
}

export const emptySystem: RealtimeSystem = {
  sampledAtMs: 1,
  host: {
    cpuPercent: 12.5, cpuBasis: 'host', load1: 0.5, load5: 0.4, load15: 0.3, memUsedBytes: 1 << 30, memTotalBytes: 4 * (1 << 30),
    memPercent: 25, memBasis: 'host', swapUsedBytes: 0, swapTotalBytes: 0, diskPercent: 40, netRxBps: 1024, netTxBps: 2048,
  },
  runtime: { goroutines: 42, heapAllocBytes: 1 << 20, heapInuseBytes: 2 << 20, gcCount: 3, gcPauseMaxMs: 0.5, fds: 20, uptimeSeconds: 3700 },
  http: {
    inflight: 2,
    groups: [
      { name: 'gateway', inflight: 1, rps: 1.5, requests5m: 100, s2xx: 90, s3xx: 0, s4xx: 5, s5xx: 5, rate5xx: 0.05, p50Ms: 20, p95Ms: 80, p99Ms: 120, bytesPerSec: 2048, panics: 0 },
      { name: 'admin', inflight: 0, rps: 0, requests5m: 0, s2xx: 0, s3xx: 0, s4xx: 0, s5xx: 0, rate5xx: null, p50Ms: null, p95Ms: null, p99Ms: null, bytesPerSec: 0, panics: 0 },
    ],
    routes: [{ route: '/v1/chat/completions', requests: 100, s5xx: 5, p95Ms: 80 }],
  },
  db: { acquired: 2, idle: 3, max: 10, usagePercent: 20, waitCount: 0, waitDurationMs: 0 },
  logQueue: { len: 5, cap: 10000, written: 100, dropped: 0, failed: 0 },
  alerts: [],
}

export function makeRealtime(over: Partial<Realtime> = {}): Realtime {
  return {
    serverTimeMs: 0, uptimeSeconds: 125, todayCalls: 0, inflight: 0, qps: 0,
    w1: emptyWindow, w5: emptyWindow, w15: emptyWindow,
    series: Array.from({ length: 60 }, (_, i) => ({ timeMs: i * 60000, calls: 0, failCount: 0, promptTokens: 0, completionTokens: 0, avgConcurrency: 0 })),
    providers: [], models: [],
    ...over,
  }
}
