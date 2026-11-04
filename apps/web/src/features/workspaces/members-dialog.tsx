import { useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Copy, MoreHorizontal, UserPlus } from 'lucide-react'
import { toast } from 'sonner'
import { workspaceApi } from '@/api/client'
import type { Invitation, InviteResult, MemberRole, Workspace, WorkspaceMember } from '@/api/types'
import { copyText } from '@/lib/clipboard'
import { fmtTime } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Field } from '@/components/form-field'

const ROLE_LABEL: Record<MemberRole, string> = { admin: '管理员', member: '成员' }

const membersKey = (id: number) => ['workspace-members', id] as const
const invitationsKey = (id: number) => ['workspace-invitations', id] as const

const inviteSchema = z.object({
  email: z.string().trim().email('请输入有效的邮箱'),
  role: z.enum(['admin', 'member']),
})
type InviteValues = z.infer<typeof inviteSchema>

/** 邀请结果：邮件未发出时给出失败原因与可手动发送的链接。 */
function LinkNotice({ result }: { result: InviteResult }) {
  return (
    <div className='space-y-2 rounded-md border border-amber-300 bg-amber-50 p-3 text-sm dark:bg-amber-950/30'>
      <p>邮件发送失败：{result.sendError || '未知原因'}，请复制链接手动发送给对方。</p>
      <div className='flex gap-2'>
        <Input readOnly value={result.inviteUrl} onFocus={(e) => e.currentTarget.select()} />
        <Button
          type='button'
          variant='outline'
          onClick={async () => {
            if (await copyText(result.inviteUrl)) toast.success('已复制')
            else toast.error('复制失败，请手动选择链接复制')
          }}
        >
          <Copy />复制
        </Button>
      </div>
    </div>
  )
}

function InviteDialog({ workspace, open, onClose }: { workspace: Workspace; open: boolean; onClose: () => void }) {
  const qc = useQueryClient()
  const [result, setResult] = useState<InviteResult | null>(null)
  const { register, handleSubmit, setValue, watch, reset, formState: { errors } } = useForm<InviteValues>({
    resolver: zodResolver(inviteSchema),
    defaultValues: { email: '', role: 'member' },
  })
  const invite = useMutation({
    mutationFn: (v: InviteValues) => workspaceApi.invite(workspace.id, v.email, v.role),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: invitationsKey(workspace.id) })
      if (r.emailSent) {
        toast.success(`邀请邮件已发送至 ${r.invitation.email}`)
        close()
      } else {
        setResult(r)
      }
    },
  })
  const close = () => {
    setResult(null)
    reset()
    onClose()
  }
  return (
    <Dialog open={open} onOpenChange={(o) => !o && close()}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle>邀请成员</DialogTitle>
          <DialogDescription>对方将收到加入「{workspace.name}」的邮件邀请，7 天内有效。</DialogDescription>
        </DialogHeader>
        {result ? (
          <LinkNotice result={result} />
        ) : (
          <form id='invite-form' onSubmit={handleSubmit((v) => invite.mutate(v))} className='space-y-4'>
            <Field label='邮箱' required error={errors.email?.message}>
              <Input type='email' autoComplete='off' placeholder='name@example.com' {...register('email')} />
            </Field>
            <Field label='角色' required hint='管理员可邀请、移除成员并调整角色'>
              <Select value={watch('role')} onValueChange={(v) => setValue('role', v as MemberRole)}>
                <SelectTrigger><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value='member'>成员</SelectItem>
                  <SelectItem value='admin'>管理员</SelectItem>
                </SelectContent>
              </Select>
            </Field>
          </form>
        )}
        <DialogFooter>
          <Button variant='outline' onClick={close}>{result ? '关闭' : '取消'}</Button>
          {!result && <Button type='submit' form='invite-form' disabled={invite.isPending}>发送邀请</Button>}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function MembersTab({ workspace, meName }: { workspace: Workspace; meName?: string }) {
  const qc = useQueryClient()
  const { data, isLoading } = useQuery({
    queryKey: membersKey(workspace.id),
    queryFn: () => workspaceApi.members(workspace.id),
  })
  const [kw, setKw] = useState('')
  const [role, setRole] = useState<'all' | MemberRole>('all')
  const [removing, setRemoving] = useState<WorkspaceMember | null>(null)
  const refresh = () => qc.invalidateQueries({ queryKey: membersKey(workspace.id) })
  const setRole_ = useMutation({
    mutationFn: (v: { m: WorkspaceMember; role: MemberRole }) =>
      workspaceApi.setMemberRole(workspace.id, v.m.userId, v.role),
    onSuccess: () => {
      toast.success('角色已调整')
      refresh()
    },
  })
  const remove = useMutation({
    mutationFn: (m: WorkspaceMember) => workspaceApi.removeMember(workspace.id, m.userId),
    onSuccess: () => {
      toast.success('已移除')
      refresh()
      qc.invalidateQueries({ queryKey: ['workspaces'] })
      setRemoving(null)
    },
  })
  const canManage = data?.canManage ?? false
  const k = kw.trim().toLowerCase()
  const rows = (data?.members ?? []).filter(
    (m) =>
      (role === 'all' || m.role === role) &&
      (!k || [m.username, m.displayName, m.email].some((s) => s.toLowerCase().includes(k)))
  )
  return (
    <div className='space-y-3'>
      <div className='flex gap-2'>
        <Input className='max-w-xs' placeholder='按用户名或邮箱搜索' value={kw} onChange={(e) => setKw(e.target.value)} />
        <Select value={role} onValueChange={(v) => setRole(v as 'all' | MemberRole)}>
          <SelectTrigger className='w-32'><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>所有角色</SelectItem>
            <SelectItem value='admin'>管理员</SelectItem>
            <SelectItem value='member'>成员</SelectItem>
          </SelectContent>
        </Select>
      </div>
      <div className='rounded-md border'>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>成员</TableHead>
              <TableHead>角色</TableHead>
              <TableHead>状态</TableHead>
              <TableHead>加入时间</TableHead>
              <TableHead>最近活跃</TableHead>
              {canManage && <TableHead className='w-10' />}
            </TableRow>
          </TableHeader>
          <TableBody>
            {isLoading && (
              <TableRow><TableCell colSpan={6} className='h-20 text-center text-muted-foreground'>加载中…</TableCell></TableRow>
            )}
            {!isLoading && rows.length === 0 && (
              <TableRow><TableCell colSpan={6} className='h-20 text-center text-muted-foreground'>暂无成员</TableCell></TableRow>
            )}
            {rows.map((m) => {
              const isMe = m.username === meName
              const name = m.displayName || m.username
              return (
                <TableRow key={m.userId}>
                  <TableCell>
                    <div className='flex items-center gap-2'>
                      <span className='flex size-8 shrink-0 items-center justify-center rounded-full bg-primary/10 text-sm font-medium text-primary'>
                        {name.slice(0, 1).toUpperCase()}
                      </span>
                      <div className='min-w-0'>
                        <div className='font-medium'>{name} {isMe && <Badge variant='outline' className='ms-1'>我</Badge>}</div>
                        <div className='truncate text-xs text-muted-foreground'>{m.email || m.username}</div>
                      </div>
                    </div>
                  </TableCell>
                  <TableCell>
                    <Badge variant={m.role === 'admin' ? 'default' : 'secondary'}>{ROLE_LABEL[m.role]}</Badge>
                  </TableCell>
                  <TableCell>
                    <Badge variant={m.status === 'active' ? 'outline' : 'secondary'}>{m.status === 'active' ? '活跃' : '已停用'}</Badge>
                  </TableCell>
                  <TableCell>{fmtTime(m.joinedAt)}</TableCell>
                  <TableCell>{fmtTime(m.lastLoginAt)}</TableCell>
                  {canManage && (
                    <TableCell>
                      {!isMe && (
                        <DropdownMenu>
                          <DropdownMenuTrigger asChild>
                            <Button variant='ghost' size='icon' className='size-8'><MoreHorizontal /></Button>
                          </DropdownMenuTrigger>
                          <DropdownMenuContent align='end'>
                            <DropdownMenuItem
                              onClick={() => setRole_.mutate({ m, role: m.role === 'admin' ? 'member' : 'admin' })}
                            >
                              调整为{m.role === 'admin' ? '成员' : '管理员'}
                            </DropdownMenuItem>
                            <DropdownMenuSeparator />
                            <DropdownMenuItem className='text-destructive' onClick={() => setRemoving(m)}>移除</DropdownMenuItem>
                          </DropdownMenuContent>
                        </DropdownMenu>
                      )}
                    </TableCell>
                  )}
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
      </div>
      <ConfirmDialog
        open={!!removing}
        onOpenChange={(o) => !o && setRemoving(null)}
        title='移除成员'
        desc={`确定将「${removing?.displayName || removing?.username}」移出工作空间「${workspace.name}」吗？`}
        confirmText='移除'
        cancelBtnText='取消'
        destructive
        isLoading={remove.isPending}
        handleConfirm={() => removing && remove.mutate(removing)}
      />
    </div>
  )
}

function InvitationsTab({ workspace }: { workspace: Workspace }) {
  const qc = useQueryClient()
  const { data, isLoading } = useQuery({
    queryKey: invitationsKey(workspace.id),
    queryFn: () => workspaceApi.invitations(workspace.id),
  })
  const [resent, setResent] = useState<InviteResult | null>(null)
  const [revoking, setRevoking] = useState<Invitation | null>(null)
  const refresh = () => qc.invalidateQueries({ queryKey: invitationsKey(workspace.id) })
  const resend = useMutation({
    mutationFn: (i: Invitation) => workspaceApi.resendInvitation(workspace.id, i.id),
    onSuccess: (r) => {
      refresh()
      if (r.emailSent) toast.success(`邀请邮件已重新发送至 ${r.invitation.email}`)
      else setResent(r)
    },
  })
  const revoke = useMutation({
    mutationFn: (i: Invitation) => workspaceApi.revokeInvitation(workspace.id, i.id),
    onSuccess: () => {
      toast.success('邀请已撤销')
      refresh()
      setRevoking(null)
    },
  })
  return (
    <div className='space-y-3'>
      {resent && <LinkNotice result={resent} />}
      <div className='rounded-md border'>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>邮箱</TableHead>
              <TableHead>角色</TableHead>
              <TableHead>状态</TableHead>
              <TableHead>邀请人</TableHead>
              <TableHead>过期时间</TableHead>
              <TableHead className='text-end'>操作</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {isLoading && (
              <TableRow><TableCell colSpan={6} className='h-20 text-center text-muted-foreground'>加载中…</TableCell></TableRow>
            )}
            {!isLoading && data?.length === 0 && (
              <TableRow><TableCell colSpan={6} className='h-20 text-center text-muted-foreground'>暂无待处理邀请</TableCell></TableRow>
            )}
            {data?.map((i) => (
              <TableRow key={i.id}>
                <TableCell>
                  <div>{i.email}</div>
                  {i.lastSendError && <div className='text-xs text-destructive'>发送失败：{i.lastSendError}</div>}
                </TableCell>
                <TableCell><Badge variant='secondary'>{ROLE_LABEL[i.role]}</Badge></TableCell>
                <TableCell>
                  <Badge variant={i.status === 'pending' ? 'outline' : 'secondary'}>
                    {i.status === 'pending' ? '待接受' : '已过期'}
                  </Badge>
                </TableCell>
                <TableCell>{i.invitedBy || '-'}</TableCell>
                <TableCell>{fmtTime(i.expiresAt)}</TableCell>
                <TableCell className='space-x-1 text-end'>
                  <Button variant='ghost' size='sm' disabled={resend.isPending} onClick={() => resend.mutate(i)}>重发</Button>
                  <Button variant='ghost' size='sm' className='text-destructive' onClick={() => setRevoking(i)}>撤销</Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <ConfirmDialog
        open={!!revoking}
        onOpenChange={(o) => !o && setRevoking(null)}
        title='撤销邀请'
        desc={`确定撤销对「${revoking?.email}」的邀请吗？已发出的链接将立即失效。`}
        confirmText='撤销'
        cancelBtnText='取消'
        destructive
        isLoading={revoke.isPending}
        handleConfirm={() => revoking && revoke.mutate(revoking)}
      />
    </div>
  )
}

/** 工作空间成员管理弹窗：成员 / 待处理邀请两个 Tab。 */
export function MembersDialog({
  workspace,
  meName,
  onClose,
}: {
  workspace: Workspace
  meName?: string
  onClose: () => void
}) {
  const [tab, setTab] = useState<'members' | 'invitations'>('members')
  const [inviting, setInviting] = useState(false)
  const members = useQuery({ queryKey: membersKey(workspace.id), queryFn: () => workspaceApi.members(workspace.id) })
  const invitations = useQuery({
    queryKey: invitationsKey(workspace.id),
    queryFn: () => workspaceApi.invitations(workspace.id),
    enabled: members.data?.canManage === true,
  })
  const canManage = members.data?.canManage ?? false
  return (
    <>
      <Dialog open onOpenChange={(o) => !o && onClose()}>
        <DialogContent className='h-[60vh] sm:max-w-[900px]'>
          <DialogHeader>
            <div className='flex items-start justify-between gap-4 pe-6'>
              <div className='space-y-1.5'>
                <DialogTitle>{workspace.name} · 成员管理</DialogTitle>
                <DialogDescription>管理本工作空间的成员、角色与邀请。</DialogDescription>
              </div>
              {canManage && (
                <Button onClick={() => setInviting(true)}><UserPlus />邀请成员</Button>
              )}
            </div>
          </DialogHeader>
          <Tabs value={tab} onValueChange={(v) => setTab(v as typeof tab)}>
            <TabsList>
              <TabsTrigger value='members'>成员 · {members.data?.members.length ?? 0}</TabsTrigger>
              {canManage && <TabsTrigger value='invitations'>待处理邀请 · {invitations.data?.length ?? 0}</TabsTrigger>}
            </TabsList>
          </Tabs>
          <div className='min-h-0 flex-1 overflow-y-auto'>
            {tab === 'members' || !canManage ? (
              <MembersTab workspace={workspace} meName={meName} />
            ) : (
              <InvitationsTab workspace={workspace} />
            )}
          </div>
        </DialogContent>
      </Dialog>
      <InviteDialog workspace={workspace} open={inviting} onClose={() => setInviting(false)} />
    </>
  )
}
