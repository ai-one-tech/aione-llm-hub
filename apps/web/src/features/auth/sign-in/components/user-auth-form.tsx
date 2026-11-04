import { useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useNavigate } from '@tanstack/react-router'
import { useQueryClient } from '@tanstack/react-query'
import { Loader2, LogIn } from 'lucide-react'
import { toast } from 'sonner'
import { authApi } from '@/api/client'
import { useAuthStore } from '@/stores/auth-store'
import { errorMessage } from '@/lib/handle-server-error'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/form-field'
import { PasswordInput } from '@/components/password-input'

const formSchema = z.object({
  username: z.string().trim().min(1, '请输入用户名或邮箱'),
  password: z.string().min(1, '请输入密码'),
})

type FormValues = z.infer<typeof formSchema>

interface UserAuthFormProps extends React.HTMLAttributes<HTMLFormElement> {
  redirectTo?: string
  /** 默认填入「用户名或邮箱」，如邀请邮箱 */
  defaultIdentifier?: string
}

// 仅允许站内路径回跳，避免开放重定向
function safeRedirect(to?: string) {
  return to && to.startsWith('/') && !to.startsWith('//') ? to : '/'
}

export function UserAuthForm({ className, redirectTo, defaultIdentifier, ...props }: UserAuthFormProps) {
  const [loading, setLoading] = useState(false)
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { auth } = useAuthStore()

  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<FormValues>({
    resolver: zodResolver(formSchema),
    defaultValues: { username: defaultIdentifier ?? '', password: '' },
  })

  async function onSubmit(values: FormValues) {
    setLoading(true)
    try {
      const me = await authApi.login(values.username, values.password)
      auth.setUser(me)
      queryClient.setQueryData(['auth', 'me'], me)
      toast.success(`欢迎回来，${me.username}`)
      navigate({ href: safeRedirect(redirectTo), replace: true })
    } catch (e) {
      toast.error(errorMessage(e))
    } finally {
      setLoading(false)
    }
  }

  return (
    <form
      onSubmit={handleSubmit(onSubmit)}
      className={cn('grid gap-4', className)}
      {...props}
    >
      <Field label='用户名或邮箱' error={errors.username?.message}>
        <Input placeholder='用户名或邮箱' autoComplete='username' {...register('username')} />
      </Field>
      <Field label='密码' error={errors.password?.message}>
        <PasswordInput placeholder='********' autoComplete='current-password' {...register('password')} />
      </Field>
      <Button type='submit' disabled={loading}>
        {loading ? <Loader2 className='animate-spin' /> : <LogIn />}
        登录
      </Button>
    </form>
  )
}
