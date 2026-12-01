import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Copy, MoreHorizontal, Plus } from 'lucide-react'
import { toast } from 'sonner'
import { apiKeyApi, sceneApi } from '@/api/client'
import type { ApiKey } from '@/api/types'
import { useWorkspaceId } from '@/hooks/use-workspace'
import { copyText } from '@/lib/clipboard'
import { fmtTime } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { PageShell } from '@/components/page-shell'
import { TableScroll } from '@/components/table-scroll'
import { StatusBadge } from '@/components/status-badge'
import { WorkspaceGate } from '@/components/workspace-gate'
import { ApiKeyDialog, KeyRevealDialog } from './api-key-dialog'

export function ApiKeys() {
  const qc = useQueryClient()
  const ws = useWorkspaceId()
  const keysKey = ['api-keys', ws]
  const { data, isLoading } = useQuery({ queryKey: keysKey, queryFn: apiKeyApi.list, enabled: ws != null })
  const scenes = useQuery({ queryKey: ['scenes', ws], queryFn: sceneApi.list, enabled: ws != null })
  const [target, setTarget] = useState<ApiKey | 'new' | null>(null)
  const [removing, setRemoving] = useState<ApiKey | null>(null)
  const [revealId, setRevealId] = useState<number | null>(null)

  const refresh = () => qc.invalidateQueries({ queryKey: keysKey })
  const toggle = useMutation({
    mutationFn: (k: ApiKey) => apiKeyApi.setStatus(k.id, k.status === 'active' ? 'disabled' : 'active'),
    onSuccess: () => { toast.success('状态已更新'); refresh() },
  })
  const remove = useMutation({
    mutationFn: (id: number) => apiKeyApi.remove(id),
    onSuccess: () => { toast.success('已删除'); setRemoving(null); refresh() },
  })
  const copyKey = async (id: number) => {
    const d = await apiKeyApi.detail(id)
    if (await copyText(d.key)) toast.success('已复制完整 Key')
    else toast.error('复制失败，请在「查看」中手动复制')
  }

  const expired = (k: ApiKey) => !!k.expireAt && new Date(k.expireAt) < new Date()

  return (
    <PageShell fixed
      title='虚拟密钥'
      description='调用方通过 Authorization: Bearer <API Key> 调用；Key 绑定当前工作空间，可限定可调用的场景。'
      actions={<Button disabled={ws == null} onClick={() => setTarget('new')}><Plus />创建 Key</Button>}
    >
      <WorkspaceGate>
        <TableScroll>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>名称</TableHead>
                <TableHead>Key（脱敏）</TableHead>
                <TableHead>状态</TableHead>
                <TableHead>场景白名单</TableHead>
                <TableHead>过期时间</TableHead>
                <TableHead>最近使用</TableHead>
                <TableHead className='text-end'>操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {isLoading && <TableRow><TableCell colSpan={7} className='h-24 text-center text-muted-foreground'>加载中…</TableCell></TableRow>}
              {data?.length === 0 && <TableRow><TableCell colSpan={7} className='h-24 text-center text-muted-foreground'>暂无虚拟密钥</TableCell></TableRow>}
              {data?.map((k) => (
                <TableRow key={k.id}>
                  <TableCell className='font-medium'>{k.name}</TableCell>
                  <TableCell className='font-mono text-sm'>
                    <div className='flex items-center gap-1'>
                      <span>{k.keyMasked}</span>
                      <Button variant='ghost' size='icon' className='size-7' aria-label='复制 Key' title='复制完整 Key' onClick={() => copyKey(k.id)}>
                        <Copy className='size-3.5' />
                      </Button>
                    </div>
                  </TableCell>
                  <TableCell>
                    <StatusBadge status={k.status} />
                    {expired(k) && <Badge variant='destructive' className='ms-1'>已过期</Badge>}
                  </TableCell>
                  <TableCell className='max-w-56'>
                    {k.sceneWhitelist.length === 0
                      ? <span className='text-muted-foreground'>不限制</span>
                      : <div className='flex flex-wrap gap-1'>{k.sceneWhitelist.map((s) => {
                          const name = scenes.data?.find((x) => x.sceneCode === s)?.name
                          return (
                            <Badge key={s} variant='secondary' className='gap-1'>
                              {name ? <>{name}<span className='font-mono text-muted-foreground'>{s}</span></> : s}
                            </Badge>
                          )
                        })}</div>}
                  </TableCell>
                  <TableCell>{k.expireAt ? fmtTime(k.expireAt) : '永久'}</TableCell>
                  <TableCell>{fmtTime(k.lastUsedAt)}</TableCell>
                  <TableCell className='text-end'>
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button variant='ghost' size='icon' className='size-8' aria-label='更多操作'>
                          <MoreHorizontal />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align='end'>
                        <DropdownMenuItem onSelect={() => setRevealId(k.id)}>查看</DropdownMenuItem>
                        <DropdownMenuItem asChild>
                          <Link to='/call-logs' search={{ apiKeyId: String(k.id) }}>查看请求日志</Link>
                        </DropdownMenuItem>
                        <DropdownMenuItem onSelect={() => setTarget(k)}>编辑</DropdownMenuItem>
                        <DropdownMenuItem onSelect={() => toggle.mutate(k)}>{k.status === 'active' ? '停用' : '启用'}</DropdownMenuItem>
                        <DropdownMenuItem variant='destructive' onSelect={() => setRemoving(k)}>删除</DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableScroll>

        <ApiKeyDialog
          target={target}
          scenes={scenes.data ?? []}
          onClose={() => setTarget(null)}
          onSaved={(created) => { refresh(); if (created) setRevealId(created) }}
        />
        <KeyRevealDialog id={revealId} onClose={() => setRevealId(null)} />
        <ConfirmDialog
          open={!!removing}
          onOpenChange={(o) => !o && setRemoving(null)}
          title='删除虚拟密钥'
          desc={`确定删除「${removing?.name}」吗？使用该 Key 的调用将立即失败。`}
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
