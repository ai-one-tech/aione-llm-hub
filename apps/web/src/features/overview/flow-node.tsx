import { Link } from '@tanstack/react-router'
import { cn } from '@/lib/utils'
import { OPEN_DOCS_EVENT } from '@/components/docs-dialog'
import { type FlowNode as Node } from './nodes'

/**
 * 流程图节点：图标托盘 + 下方文字。有 to 时整体是链接（支持键盘与中键新开），否则是说明性块。
 * 外层 div 带 data-node，托盘带 data-icon，供连线测量；核心功能放大并标注步骤。
 */
export function FlowNode({ node }: { node: Node }) {
  const Icon = node.icon
  const core = node.core
  const body = (
    <>
      <span
        data-icon
        className={cn(
          'flex items-center justify-center rounded-2xl border bg-gradient-to-b from-background to-primary/10 shadow-sm transition-colors',
          core ? 'size-16 border-primary/50 ring-4 ring-primary/10' : 'size-11',
          !node.to && 'border-dashed'
        )}
      >
        <Icon className={cn('text-primary', core ? 'size-8' : 'size-5')} />
      </span>
      <span className={cn('mt-1.5 text-center leading-tight', core ? 'text-sm font-semibold' : 'text-xs')}>{node.title}</span>
      {core && node.step && (
        <span className='mt-1 rounded-full bg-primary px-2 py-0.5 text-[11px] text-primary-foreground'>必要 · 第 {node.step} 步</span>
      )}
      {core && <span className='mt-1 max-w-40 text-center text-[11px] text-muted-foreground'>{node.desc}</span>}
      {node.details && (
        <ul className='mt-1.5 max-w-48 list-disc space-y-0.5 ps-4 text-start text-[11px] leading-snug text-muted-foreground'>
          {node.details.map((d) => (
            <li key={d}>{d}</li>
          ))}
        </ul>
      )}
      {node.next && <span className='mt-1 text-[11px] text-primary md:hidden'>{node.next}</span>}
    </>
  )
  const base = 'group flex flex-col items-center rounded-xl p-2'
  const interactive = 'hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none [&:hover_[data-icon]]:border-primary'
  return (
    <div data-node={node.id} className='relative'>
      {node.to ? (
        <Link
          to={node.to}
          title={node.desc}
          className={cn(
            base,
            'hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none',
            '[&:hover_[data-icon]]:border-primary'
          )}
        >
          {body}
        </Link>
      ) : node.action === 'docs' ? (
        <button
          type='button'
          title={node.desc + '（点击查看调用文档）'}
          onClick={() => window.dispatchEvent(new Event(OPEN_DOCS_EVENT))}
          className={cn(base, 'cursor-pointer', interactive)}
        >
          {body}
        </button>
      ) : (
        <div title={node.desc} className={base}>
          {body}
        </div>
      )}
    </div>
  )
}
