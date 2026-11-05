import { useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { MoreHorizontal, Plus } from 'lucide-react'
import { toast } from 'sonner'
import { authApi, userApi } from '@/api/client'
import { useWorkspaces } from '@/hooks/use-workspace'
import type { AdminUser } from '@/api/types'
import { fmtTime } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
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
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { AssignDialog } from '@/components/assign-dialog'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Field } from '@/components/form-field'
import { PageShell } from '@/components/page-shell'
import { TableScroll } from '@/components/table-scroll'
import { TablePagination } from '@/components/table-pagination'
import { StatusBadge } from '@/components/status-badge'

const usersKey = ['admin-users']

const passwordRule = z.string().min(8, '密码至少 8 位').max(72, '密码最长 72 位')

const createSchema = z.object({
  username: z
    .string()
    .regex(/^[A-Za-z0-9][A-Za-z0-9_.@-]{1,62}$/, '2~63 位字母、数字、下划线、点、@ 或连字符，且以字母或数字开头'),
  displayName: z.string().trim().min(1, '请输入姓名'),
  password: passwordRule,
})
type CreateValues = z.infer<typeof createSchema>

const editSchema = z.object({ displayName: z.string().trim().min(1, '请输入姓名') })
type EditValues = z.infer<typeof editSchema>

const passwordSchema = z.object({ password: passwordRule })
type PasswordValues = z.infer<typeof passwordSchema>

function UserDialog({ target, onClose }: { target: AdminUser | 'new' | null; onClose: () => void }) {
  const qc = useQueryClient()
  const editing = target && target !== 'new' ? target : null
  const form = useForm<CreateValues>({
    resolver: zodResolver(editing ? editSchema.extend({ username: z.string(), password: z.string() }) : createSchema),
    values: { username: editing?.username ?? '', displayName: editing?.displayName ?? '', password: '' },
  })
  const { register, handleSubmit, formState: { errors } } = form
  const save = useMutation({
    mutationFn: (v: CreateValues | EditValues) =>
      editing
        ? userApi.update(editing.id, v.displayName)
        : userApi.create(v as CreateValues),
    onSuccess: () => {
      toast.success(editing ? '已保存' : '用户已创建')
      qc.invalidateQueries({ queryKey: usersKey })
      onClose()
    },
  })
  return (
    <Dialog open={!!target} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle>{editing ? '编辑用户' : '新建用户'}</DialogTitle>
        </DialogHeader>
        <form id='user-form' onSubmit={handleSubmit((v) => save.mutate(v))} className='space-y-4'>
          <Field label='账号' required error={errors.username?.message} hint='登录用户名，创建后不可修改'>
            <Input disabled={!!editing} autoComplete='off' placeholder='如 zhangsan' {...register('username')} />
          </Field>
          <Field label='姓名' required error={errors.displayName?.message}>
            <Input placeholder='如 张三' {...register('displayName')} />
          </Field>
          {!editing && (
            <Field label='初始密码' required error={errors.password?.message} hint='8~72 位'>
              <Input type='password' autoComplete='new-password' {...register('password')} />
            </Field>
          )}
        </form>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button type='submit' form='user-form' disabled={save.isPending}>保存</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function PasswordDialog({ target, onClose }: { target: AdminUser | null; onClose: () => void }) {
  const { register, handleSubmit, reset, formState: { errors } } = useForm<PasswordValues>({
    resolver: zodResolver(passwordSchema),
    values: { password: '' },
  })
  const save = useMutation({
    mutationFn: (v: PasswordValues) => userApi.resetPassword(target!.id, v.password),
    onSuccess: () => {
      toast.success('密码已重置')
      reset()
      onClose()
    },
  })
  return (
    <Dialog open={!!target} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle>重置密码：{target?.displayName}（{target?.username}）</DialogTitle>
        </DialogHeader>
        <form id='pwd-form' onSubmit={handleSubmit((v) => save.mutate(v))} className='space-y-4'>
          <Field label='新密码' required error={errors.password?.message} hint='8~72 位'>
            <Input type='password' autoComplete='new-password' {...register('password')} />
          </Field>
        </form>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button type='submit' form='pwd-form' disabled={save.isPending}>确认重置</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function Users() {
  const qc = useQueryClient()
  const { data, isLoading } = useQuery({ queryKey: usersKey, queryFn: userApi.list })
  const me = useQuery({ queryKey: ['auth-me'], queryFn: authApi.me })
  // 接口一次返回全部用户，前端分页
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(20)
  const total = data?.length ?? 0
  const curPage = Math.min(page, Math.max(1, Math.ceil(total / pageSize)))
  const rows = data?.slice((curPage - 1) * pageSize, curPage * pageSize)
  const [target, setTarget] = useState<AdminUser | 'new' | null>(null)
  const [pwdTarget, setPwdTarget] = useState<AdminUser | null>(null)
  const [removing, setRemoving] = useState<AdminUser | null>(null)
  const [assigning, setAssigning] = useState<AdminUser | null>(null)
  const { data: workspaces } = useWorkspaces()

  const refresh = () => qc.invalidateQueries({ queryKey: usersKey })
  const toggle = useMutation({
    mutationFn: (u: AdminUser) => userApi.setStatus(u.id, u.status === 'active' ? 'disabled' : 'active'),
    onSuccess: () => { toast.success('状态已更新'); refresh() },
  })
  const assign = useMutation({
    mutationFn: (ids: number[]) => userApi.setWorkspaces(assigning!.id, ids),
    onSuccess: () => { toast.success('工作空间已更新'); setAssigning(null); refresh() },
  })
  const remove = useMutation({
    mutationFn: (id: number) => userApi.remove(id),
    onSuccess: () => { toast.success('已删除'); setRemoving(null); refresh() },
  })

  return (
    <PageShell fixed
      title='用户'
      description='管理可登录本平台的账号。停用或删除后，该用户已登录的会话立即失效。'
      actions={<Button onClick={() => setTarget('new')}><Plus />新建用户</Button>}
    >
      <TableScroll>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>账号</TableHead>
              <TableHead>姓名</TableHead>
              <TableHead>拥有的工作空间</TableHead>
              <TableHead>状态</TableHead>
              <TableHead>最近登录</TableHead>
              <TableHead>创建人</TableHead>
              <TableHead>创建时间</TableHead>
              <TableHead className='text-end'>操作</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {isLoading && (
              <TableRow><TableCell colSpan={8} className='h-24 text-center text-muted-foreground'>加载中…</TableCell></TableRow>
            )}
            {rows?.map((u) => {
              const isMe = u.username === me.data?.username
              return (
                <TableRow key={u.id}>
                  <TableCell className='font-mono text-sm'>
                    {u.username} {isMe && <Badge className='ms-2'>当前</Badge>}
                  </TableCell>
                  <TableCell className='font-medium'>{u.displayName}</TableCell>
                  <TableCell>
                    {u.isSuper ? (
                      <Badge variant='secondary'>超级管理员 · 全部空间</Badge>
                    ) : u.workspaces.length === 0 ? (
                      <span className='text-muted-foreground'>-</span>
                    ) : (
                      <div className='flex flex-wrap gap-1'>
                        {u.workspaces.map((w) => <Badge key={w.id} variant='outline'>{w.name}</Badge>)}
                      </div>
                    )}
                  </TableCell>
                  <TableCell><StatusBadge status={u.status} /></TableCell>
                  <TableCell>{fmtTime(u.lastLoginAt)}</TableCell>
                  <TableCell>{u.createdBy || '-'}</TableCell>
                  <TableCell>{fmtTime(u.createdAt)}</TableCell>
                  <TableCell className='text-end'>
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button variant='ghost' size='icon' className='size-8' aria-label='更多操作'>
                          <MoreHorizontal />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align='end'>
                        <DropdownMenuItem onSelect={() => setTarget(u)}>编辑</DropdownMenuItem>
                        {!u.isSuper && (
                          <DropdownMenuItem onSelect={() => setAssigning(u)}>分配空间</DropdownMenuItem>
                        )}
                        <DropdownMenuItem onSelect={() => setPwdTarget(u)}>重置密码</DropdownMenuItem>
                        {!isMe && !u.isSuper && (
                          <>
                            <DropdownMenuItem onSelect={() => toggle.mutate(u)}>
                              {u.status === 'active' ? '停用' : '启用'}
                            </DropdownMenuItem>
                            <DropdownMenuSeparator />
                            <DropdownMenuItem variant='destructive' onSelect={() => setRemoving(u)}>删除</DropdownMenuItem>
                          </>
                        )}
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </TableCell>
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
      </TableScroll>
      <TablePagination total={total} page={curPage} pageSize={pageSize} onChange={(p, n) => { setPage(p); setPageSize(n) }} />

      <UserDialog target={target} onClose={() => setTarget(null)} />
      {assigning && (
        <AssignDialog
          key={assigning.id}
          open
          title={`分配工作空间：${assigning.displayName}（${assigning.username}）`}
          options={(workspaces ?? []).map((w) => ({ id: w.id, label: w.name, sub: w.code, people: (w.members ?? []).map((m) => m.displayName || m.username) }))}
          initial={assigning.workspaces.map((w) => w.id)}
          emptyText='暂无工作空间'
          isPending={assign.isPending}
          onSave={(ids) => assign.mutate(ids)}
          onClose={() => setAssigning(null)}
        />
      )}
      <PasswordDialog target={pwdTarget} onClose={() => setPwdTarget(null)} />
      <ConfirmDialog
        open={!!removing}
        onOpenChange={(o) => !o && setRemoving(null)}
        title='删除用户'
        desc={`确定删除用户「${removing?.displayName}（${removing?.username}）」吗？删除后该账号无法再登录。`}
        confirmText='删除'
        cancelBtnText='取消'
        destructive
        isLoading={remove.isPending}
        handleConfirm={() => removing && remove.mutate(removing.id)}
      />
    </PageShell>
  )
}
