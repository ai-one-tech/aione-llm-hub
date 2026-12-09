import { useMemo, useRef } from 'react'
import { Network } from 'lucide-react'
import { useCurrentWorkspace } from '@/hooks/use-workspace'
import { useAuthStore } from '@/stores/auth-store'
import { Badge } from '@/components/ui/badge'
import { PageShell } from '@/components/page-shell'
import { FlowEdges } from './flow-edges'
import { FlowNode } from './flow-node'
import { edges, nodes } from './nodes'

/** 一层：顶部为层名与说明，下方 4 列等宽网格（与调用链路列对齐，竖向连线笔直；左侧留空，不挡横向连线）。 */
function Lane({ title, hint, children }: { title: string; hint: string; children: React.ReactNode }) {
  return (
    <div>
      <div className='mb-1 flex items-baseline gap-2'>
        <span className='text-sm font-semibold text-primary'>{title}</span>
        <span className='text-[11px] text-muted-foreground'>{hint}</span>
      </div>
      <div className='grid items-start gap-3 sm:grid-cols-2 md:grid-cols-4'>{children}</div>
    </div>
  )
}

export function Overview() {
  const isSuper = useAuthStore((s) => s.auth.user?.isSuper)
  const ws = useCurrentWorkspace()
  const container = useRef<HTMLDivElement>(null)
  const visible = useMemo(
    () => new Set(Object.values(nodes).filter((n) => isSuper || !n.superOnly).map((n) => n.id)),
    [isSuper]
  )

  return (
    <PageShell title='总览' description='平台在调用链路中的位置、上下游与各功能模块；点击节点可直接跳转。'>
      <div className='mb-6 flex flex-wrap items-center gap-x-4 gap-y-2 rounded-lg border bg-card p-4'>
        <Network className='size-5 text-primary' />
        <div className='min-w-0 flex-1'>
          <div className='font-semibold'>AiOne LLM Hub · 统一 LLM 调用网关</div>
          <p className='text-sm text-muted-foreground'>业务只认 sceneCode，供应商、模型、提示词与参数的变更不改业务代码；所有调用留痕，可回放评测后再发布。</p>
        </div>
        <div className='flex items-center gap-2 text-sm'>
          <Badge variant={isSuper ? 'default' : 'secondary'}>{isSuper ? '超级管理员' : '普通管理员'}</Badge>
          <span className='text-muted-foreground'>当前工作空间：</span>
          <span className='font-medium'>{ws?.name ?? '未选择'}</span>
        </div>
      </div>

      <div ref={container} className='relative grid items-start gap-8 rounded-2xl bg-muted/40 p-4 md:grid-cols-[auto_minmax(0,1fr)_auto] md:gap-x-12 md:p-6'>
        <FlowEdges container={container} edges={edges} visible={visible} />

        {/* 下游域（调用方）：与系统域第一行对齐 */}
        <div className='md:mt-[78px]'>
          <div className='mb-2 text-center text-xs font-semibold text-muted-foreground'>下游域</div>
          <div className='md:pt-2.5'><FlowNode node={nodes.caller} /></div>
        </div>

        {/* 系统域：按层纵向排列，同层内水平连线 */}
        <div className='rounded-2xl border-2 border-dashed border-primary/40 bg-primary/[0.03] p-4'>
          <div className='mb-4 flex h-6 items-center gap-2'>
            <span className='text-sm font-semibold text-primary'>系统域 · AiOne LLM Hub</span>
            <span className='text-xs text-muted-foreground'>统一 LLM 调用网关</span>
          </div>
          <div className='space-y-14'>
            <Lane title='调用链路' hint='按 1→2→3 配置后即可调用'>
              <div className='md:pt-2.5'><FlowNode node={nodes.gateway} /></div>
              <FlowNode node={nodes.apikey} />
              <FlowNode node={nodes.scene} />
              <FlowNode node={nodes.provider} />
            </Lane>
            {/* 第 3 列留空：场景 → 请求日志的竖向连线从这里穿过 */}
            <Lane title='评测优化' hint='用历史日志或样本回放，择优发布为场景新版本；回放与调试同样产生日志和用量'>
              <FlowNode node={nodes.datasets} />
              <FlowNode node={nodes.tasks} />
              <div className='hidden md:block' />
              <FlowNode node={nodes.playground} />
            </Lane>
            <Lane title='可观测' hint='每次调用自动产生日志与用量'>
              <div className='hidden md:block' />
              <div className='hidden md:block' />
              <FlowNode node={nodes.logs} />
              <FlowNode node={nodes.usage} />
            </Lane>
            <Lane title='管理与配置' hint='访问控制与运行参数'>
              <FlowNode node={nodes.workspaces} />
              <FlowNode node={nodes.mcp} />
              {visible.has('users') && <FlowNode node={nodes.users} />}
            </Lane>
          </div>
        </div>

        {/* 上游域（模型提供方） */}
        <div className='md:mt-[78px]'>
          <div className='mb-2 text-center text-xs font-semibold text-muted-foreground'>上游域</div>
          <div className='md:pt-2.5'><FlowNode node={nodes.upstream} /></div>
        </div>
      </div>
    </PageShell>
  )
}
