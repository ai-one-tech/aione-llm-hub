import { useEffect, useState } from 'react'
import { type FlowEdge, type Side } from './nodes'

type Line = { key: string; d: string; label?: string; lx: number; ly: number }
type Pt = { x: number; y: number }

const NORMAL: Record<Side, Pt> = { l: { x: -1, y: 0 }, r: { x: 1, y: 0 }, t: { x: 0, y: -1 }, b: { x: 0, y: 1 } }

/** 按节点图标托盘的实际位置绘制带箭头的动态虚线；窄屏隐藏。 */
export function FlowEdges({
  container,
  edges,
  visible,
}: {
  container: React.RefObject<HTMLDivElement | null>
  edges: FlowEdge[]
  visible: Set<string>
}) {
  const [lines, setLines] = useState<Line[]>([])

  useEffect(() => {
    // 子组件 effect 先于父级 ref 赋值执行，此时 container.current 可能为 null；
    // 因此每次计算时再读取，取不到就跳过，等下一次定时器。
    const compute = (): string => {
      const root = container.current
      if (!root) return ''
      const base = root.getBoundingClientRect()
      const anchor = (id: string, side: Side): Pt | null => {
        const wrap = root.querySelector<HTMLElement>(`[data-node="${id}"]`)
        const el = side === 't' || side === 'b' ? wrap : (wrap?.querySelector<HTMLElement>('[data-icon]') ?? wrap)
        if (!el) return null
        const r = el.getBoundingClientRect()
        const gap = 6
        const cx = (r.left + r.right) / 2 - base.left
        const cy = (r.top + r.bottom) / 2 - base.top
        if (side === 'l') return { x: r.left - base.left - gap, y: cy }
        if (side === 'r') return { x: r.right - base.left + gap, y: cy }
        if (side === 't') return { x: cx, y: r.top - base.top - gap }
        return { x: cx, y: r.bottom - base.top + gap }
      }
      const out: Line[] = []
      for (const e of edges) {
        if (!visible.has(e.from) || !visible.has(e.to)) continue
        const p1 = anchor(e.from, e.fromSide)
        const p2 = anchor(e.to, e.toSide)
        if (!p1 || !p2) continue
        const n = Math.max(30, Math.hypot(p2.x - p1.x, p2.y - p1.y) * 0.4)
        const n1 = NORMAL[e.fromSide]
        const n2 = NORMAL[e.toSide]
        const c1 = { x: p1.x + n1.x * n, y: p1.y + n1.y * n }
        const c2 = { x: p2.x + n2.x * n, y: p2.y + n2.y * n }
        out.push({
          key: `${e.from}-${e.to}`,
          d: `M${p1.x},${p1.y} C${c1.x},${c1.y} ${c2.x},${c2.y} ${p2.x},${p2.y}`,
          label: e.label,
          lx: (p1.x + 3 * c1.x + 3 * c2.x + p2.x) / 8,
          ly: (p1.y + 3 * c1.y + 3 * c2.y + p2.y) / 8,
        })
      }
      parsed.current = out
      return out.map((l) => l.d).join('|')
    }
    // 节点位置可能因字体、侧边栏动画、路由切换等在容器尺寸不变时变化，
    // 因此每 100ms 比对一次坐标签名，变化才重画（仅 7 条线，开销可忽略）。
    let last = ''
    const tick = () => {
      const next = compute()
      if (next !== last) {
        last = next
        setLines(parsed.current)
      }
    }
    const parsed = { current: [] as Line[] }
    tick()
    // 用定时器而非 rAF：标签页在后台/被节流时 rAF 不触发，会导致线条一直不画
    const timer = window.setInterval(tick, 100)
    return () => window.clearInterval(timer)
  }, [container, edges, visible])

  return (
    <svg
      aria-hidden
      data-flow-edges={lines.length}
      className='pointer-events-none absolute inset-0 z-10 h-full w-full overflow-visible text-primary max-md:hidden'
    >
      <style>{`@keyframes flow-dash{to{stroke-dashoffset:-20}}.flow-line{stroke-dasharray:6 4;animation:flow-dash .8s linear infinite}@media (prefers-reduced-motion:reduce){.flow-line{animation:none}}`}</style>
      <defs>
        <marker id='flow-arrow' viewBox='0 0 10 10' refX='8' refY='5' markerWidth='7' markerHeight='7' orient='auto'>
          <path d='M0,0 L10,5 L0,10 z' fill='currentColor' />
        </marker>
      </defs>
      {lines.map((l) => (
        <g key={l.key}>
          <path d={l.d} fill='none' stroke='currentColor' strokeWidth={2} className='flow-line' markerEnd='url(#flow-arrow)' />
          {l.label && (
            <text x={l.lx} y={l.ly - 6} textAnchor='middle' paintOrder='stroke' className='fill-primary stroke-background text-[11px] font-medium [stroke-width:4px]'>
              {l.label}
            </text>
          )}
        </g>
      ))}
    </svg>
  )
}
