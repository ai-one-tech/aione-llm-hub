import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Eye, MoreHorizontal, Plus } from 'lucide-react'
import { toast } from 'sonner'
import { mcpTokenApi } from '@/api/client'
import type { McpToken } from '@/api/types'
import { useWorkspaceId } from '@/hooks/use-workspace'
import { useAuthStore } from '@/stores/auth-store'
import { fmtTime } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { PageShell } from '@/components/page-shell'
import { TableScroll } from '@/components/table-scroll'
import { StatusBadge } from '@/components/status-badge'
import { WorkspaceGate } from '@/components/workspace-gate'
import { TokenDialog, TokenRevealDialog } from './token-dialog'

export function McpTokens() {
  const qc = useQueryClient()
  const ws = useWorkspaceId()
  const listKey = ['mcp-tokens', ws]
  const me = useAuthStore((st) => st.auth.user)
  // 令牌所属用户本人或超级管理员才能查看（后端同样校验）；令牌创建者即所属用户
  const canReveal = (t: McpToken) => !!me && (me.isSuper || me.username === t.createdBy)
  const revealHint = (t: McpToken) =>
    !t.viewable ? '该令牌创建于旧版本，无法再次查看，请重新创建' : !canReveal(t) ? '仅令牌所属用户或超级管理员可查看' : undefined
  const { data, isLoading, isError } = useQuery({ queryKey: listKey, queryFn: mcpTokenApi.list, enabled: ws != null, retry: false })
  const [creating, setCreating] = useState(false)
  const [removing, setRemoving] = useState<McpToken | null>(null)
  const [revealed, setRevealed] = useState<{ title: string; token: string } | null>(null)

  const refresh = () => qc.invalidateQueries({ queryKey: listKey })
  const toggle = useMutation({
    mutationFn: (t: McpToken) => mcpTokenApi.setStatus(t.id, t.status === 'active' ? 'disabled' : 'active'),
    onSuccess: () => { toast.success('状态已更新'); refresh() },
  })
  // 完整令牌不长期留在缓存里：用 mutation 即取即用，关闭弹窗即丢弃
  const reveal = useMutation({
    mutationFn: (t: McpToken) => mcpTokenApi.reveal(t.id),
    onSuccess: (r, t) => setRevealed({ title: `MCP 令牌：${t.name}`, token: r.token }),
  })
  const remove = useMutation({
    mutationFn: (id: number) => mcpTokenApi.remove(id),
    onSuccess: () => { toast.success('已删除'); setRemoving(null); refresh() },
  })
  const expired = (t: McpToken) => !!t.expireAt && new Date(t.expireAt) < new Date()

  return (
    <PageShell fixed
      title='MCP 令牌'
      description='MCP 客户端（如 Claude Code）以 Authorization: Bearer <令牌> 访问 /mcp 管理本工作空间；令牌继承创建者的权限，仅工作空间管理员可管理；完整令牌仅创建者本人或超级管理员可再次查看。令牌绑定一个工作空间，默认作用于该空间；场景、调用日志、虚拟密钥类工具可传 workspaceId 切换到创建者有权访问的其他空间。'
      actions={<Button disabled={ws == null} onClick={() => setCreating(true)}><Plus />创建令牌</Button>}
    >
      <WorkspaceGate>
        <TableScroll>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>名称</TableHead>
                <TableHead>令牌</TableHead>
                <TableHead>状态</TableHead>
                <TableHead>过期时间</TableHead>
                <TableHead>最近使用</TableHead>
                <TableHead>创建人</TableHead>
                <TableHead className='text-end'>操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {isLoading && <TableRow><TableCell colSpan={7} className='h-24 text-center text-muted-foreground'>加载中…</TableCell></TableRow>}
              {isError && <TableRow><TableCell colSpan={7} className='h-24 text-center text-muted-foreground'>无法加载：仅超级管理员或工作空间管理员可管理 MCP 令牌</TableCell></TableRow>}
              {data?.length === 0 && <TableRow><TableCell colSpan={7} className='h-24 text-center text-muted-foreground'>暂无 MCP 令牌</TableCell></TableRow>}
              {data?.map((t) => (
                <TableRow key={t.id}>
                  <TableCell className='font-medium'>{t.name}</TableCell>
                  <TableCell className='font-mono text-sm'>
                    <div className='flex items-center gap-1'>
                      <span>{t.tokenPrefix}…</span>
                      <Button
                        variant='ghost' size='icon' className='size-7' aria-label='查看令牌'
                        disabled={!t.viewable || !canReveal(t) || reveal.isPending}
                        title={revealHint(t) ?? '查看完整令牌'}
                        onClick={() => reveal.mutate(t)}
                      >
                        <Eye className='size-3.5' />
                      </Button>
                    </div>
                  </TableCell>
                  <TableCell>
                    <StatusBadge status={t.status} />
                    {expired(t) && <Badge variant='destructive' className='ms-1'>已过期</Badge>}
                  </TableCell>
                  <TableCell>{t.expireAt ? fmtTime(t.expireAt) : '永久'}</TableCell>
                  <TableCell>{fmtTime(t.lastUsedAt)}</TableCell>
                  <TableCell>{t.createdBy}</TableCell>
                  <TableCell className='text-end'>
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button variant='ghost' size='icon' className='size-8' aria-label='更多操作'><MoreHorizontal /></Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align='end'>
                        <DropdownMenuItem
                          disabled={!t.viewable || !canReveal(t)}
                          title={revealHint(t)}
                          onSelect={() => reveal.mutate(t)}
                        >查看</DropdownMenuItem>
                        <DropdownMenuItem onSelect={() => toggle.mutate(t)}>{t.status === 'active' ? '停用' : '启用'}</DropdownMenuItem>
                        <DropdownMenuItem variant='destructive' onSelect={() => setRemoving(t)}>删除</DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableScroll>

        <TokenDialog open={creating} onClose={() => setCreating(false)} onCreated={(t) => { refresh(); setRevealed({ title: 'MCP 令牌已创建', token: t.token }) }} />
        <TokenRevealDialog token={revealed?.token ?? null} title={revealed?.title ?? ''} onClose={() => setRevealed(null)} />
        <ConfirmDialog
          open={!!removing}
          onOpenChange={(o) => !o && setRemoving(null)}
          title='删除 MCP 令牌'
          desc={`确定删除「${removing?.name}」吗？使用该令牌的 MCP 客户端将立即失去访问。`}
          confirmText='删除'
          cancelBtnText='取消'
          destructive
          isLoading={remove.isPending}
          handleConfirm={() => removing && remove.mutate(removing.id)}
        />
      </WorkspaceGate>
    </PageShell>
  )
}
