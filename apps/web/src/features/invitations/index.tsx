import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { Link, useNavigate, useParams } from '@tanstack/react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { toast } from 'sonner'
import { authApi, invitationApi, workspaceApi } from '@/api/client'
import { errorMessage } from '@/lib/handle-server-error'
import { useAuthStore } from '@/stores/auth-store'
import { useWorkspaceStore } from '@/stores/workspace-store'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/form-field'
import { PasswordInput } from '@/components/password-input'
import { AuthLayout } from '@/features/auth/auth-layout'

const schema = z
  .object({
    username: z
      .string()
      .regex(/^[A-Za-z0-9][A-Za-z0-9_.@-]{1,62}$/, '2~63 位字母、数字、下划线、点、@ 或连字符，且以字母或数字开头'),
    displayName: z.string().trim().min(1, '请输入姓名'),
    password: z.string().min(8, '密码至少 8 位').max(72, '密码最长 72 位'),
    confirm: z.string(),
  })
  .refine((v) => v.password === v.confirm, { path: ['confirm'], message: '两次输入的密码不一致' })
type Values = z.infer<typeof schema>

const ROLE_LABEL = { admin: '管理员', member: '成员' } as const

function RegisterForm({ token, email, onDone }: { token: string; email: string; onDone: () => void | Promise<void> }) {
  const qc = useQueryClient()
  const { register, handleSubmit, formState: { errors } } = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { username: '', displayName: '', password: '', confirm: '' },
  })
  const submit = useMutation({
    mutationFn: (v: Values) =>
      invitationApi.register(token, { username: v.username, displayName: v.displayName, password: v.password }),
    onSuccess: (me) => {
      useAuthStore.getState().auth.setUser(me)
      qc.setQueryData(['auth', 'me'], me)
      qc.invalidateQueries({ queryKey: ['auth', 'me'] })
      toast.success('注册成功，已加入工作空间')
      onDone()
    },
    onError: (e) => toast.error(errorMessage(e)),
  })
  return (
    <form onSubmit={handleSubmit((v) => submit.mutate(v))} className='grid gap-4'>
      <Field label='邮箱'>
        <Input value={email} readOnly disabled />
      </Field>
      <Field label='用户名' required error={errors.username?.message} hint='登录用户名，创建后不可修改'>
        <Input autoComplete='username' placeholder='如 zhangsan' {...register('username')} />
      </Field>
      <Field label='姓名' required error={errors.displayName?.message}>
        <Input placeholder='如 张三' {...register('displayName')} />
      </Field>
      <Field label='密码' required error={errors.password?.message} hint='8~72 位'>
        <PasswordInput autoComplete='new-password' {...register('password')} />
      </Field>
      <Field label='确认密码' required error={errors.confirm?.message}>
        <PasswordInput autoComplete='new-password' {...register('confirm')} />
      </Field>
      <Button type='submit' disabled={submit.isPending}>
        {submit.isPending && <Loader2 className='animate-spin' />}
        注册并加入
      </Button>
    </form>
  )
}

export function InvitationAccept() {
  const { token } = useParams({ from: '/invitations/$token' })
  const navigate = useNavigate()
  const setWorkspaceId = useWorkspaceStore((s) => s.setWorkspaceId)

  const preview = useQuery({
    queryKey: ['invitation', token],
    queryFn: () => invitationApi.preview(token),
    retry: false,
  })
  // 登录态探测：401 即视为未登录
  const me = useQuery({ queryKey: ['auth', 'me'], queryFn: authApi.me, retry: false, staleTime: 30 * 1000 })

  const accept = useMutation({
    mutationFn: () => invitationApi.accept(token),
    onSuccess: (r) => {
      setWorkspaceId(r.workspaceId)
      toast.success('已加入工作空间')
      navigate({ to: '/', replace: true })
    },
    onError: (e) => toast.error(errorMessage(e)),
  })

  const done = async () => {
    // 注册成功后后端已把该用户加入工作空间；新账号仅属于该空间，切到它即可
    try {
      const list = await workspaceApi.list()
      if (list.length > 0) setWorkspaceId(list[0].id)
    } catch {
      // 忽略：进入系统后可手动切换
    }
    navigate({ to: '/', replace: true })
  }

  const inv = preview.data
  let body: React.ReactNode
  let title = '工作空间邀请'
  let desc: React.ReactNode = null

  if (preview.isLoading || me.isLoading) {
    body = <div className='flex justify-center py-6'><Loader2 className='animate-spin' /></div>
  } else if (preview.isError || !inv) {
    title = '邀请不可用'
    desc = errorMessage(preview.error)
    body = (
      <Button variant='outline' onClick={() => navigate({ to: '/sign-in' })}>前往登录</Button>
    )
  } else {
    desc = `${inv.invitedBy || '管理员'} 邀请你加入「${inv.workspaceName}」，角色：${ROLE_LABEL[inv.role]}`
    if (me.data) {
      body = (
        <Button disabled={accept.isPending} onClick={() => accept.mutate()}>
          {accept.isPending && <Loader2 className='animate-spin' />}
          接受邀请（当前账号：{me.data.username}）
        </Button>
      )
    } else if (inv.userExists) {
      body = (
        <div className='grid gap-3'>
          <p className='text-sm text-muted-foreground'>邀请邮箱 {inv.email} 已有账号，请登录后接受邀请。</p>
          <Button
            onClick={() =>
              navigate({ to: '/sign-in', search: { redirect: `/invitations/${token}`, email: inv.email } })
            }
          >
            去登录
          </Button>
          <Button
            variant='outline'
            onClick={() =>
              navigate({ to: '/sign-up', search: { redirect: `/invitations/${token}`, email: inv.email } })
            }
          >
            用邮箱验证码登录
          </Button>
        </div>
      )
    } else {
      body = (
        <div className='grid gap-3'>
          <RegisterForm token={token} email={inv.email} onDone={done} />
          <p className='text-center text-sm text-muted-foreground'>
            已有账号？
            <Link
              to='/sign-in'
              search={{ redirect: `/invitations/${token}`, email: inv.email }}
              className='ms-1 underline underline-offset-4 hover:text-primary'
            >
              去登录
            </Link>
          </p>
        </div>
      )
    }
  }

  return (
    <AuthLayout>
      <Card className='w-[min(26rem,calc(100vw-2rem))] max-w-none gap-4'>
        <CardHeader>
          <CardTitle className='text-lg tracking-tight'>{title}</CardTitle>
          {desc && <CardDescription>{desc}</CardDescription>}
        </CardHeader>
        <CardContent>{body}</CardContent>
      </Card>
    </AuthLayout>
  )
}
