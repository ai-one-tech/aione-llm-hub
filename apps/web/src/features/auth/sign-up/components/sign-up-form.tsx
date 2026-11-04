import { useEffect, useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useNavigate } from '@tanstack/react-router'
import { useQueryClient } from '@tanstack/react-query'
import { Loader2, UserPlus } from 'lucide-react'
import { toast } from 'sonner'
import { authApi } from '@/api/client'
import { useAuthStore } from '@/stores/auth-store'
import { errorMessage } from '@/lib/handle-server-error'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { InputOTP, InputOTPGroup, InputOTPSlot } from '@/components/ui/input-otp'
import { Field } from '@/components/form-field'
import { PasswordInput } from '@/components/password-input'

const RESEND_SECONDS = 60
const CODE_LENGTH = 6

const emailSchema = z.string().trim().email('请输入有效的邮箱')

const completeSchema = z
  .object({
    username: z
      .string()
      .regex(/^[A-Za-z0-9][A-Za-z0-9_.@-]{1,62}$/, '2~63 位字母、数字、下划线、点、@ 或连字符，且以字母或数字开头'),
    password: z.string().min(8, '密码至少 8 位').max(72, '密码最长 72 位'),
    confirm: z.string(),
  })
  .refine((v) => v.password === v.confirm, { path: ['confirm'], message: '两次输入的密码不一致' })

type CompleteValues = z.infer<typeof completeSchema>

// 仅允许站内路径回跳，避免开放重定向
function safeRedirect(to?: string) {
  return to && to.startsWith('/') && !to.startsWith('//') ? to : '/'
}

interface SignUpFormProps {
  defaultEmail?: string
  redirectTo?: string
}

export function SignUpForm({ defaultEmail, redirectTo }: SignUpFormProps) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { auth } = useAuthStore()

  const [email, setEmail] = useState(defaultEmail ?? '')
  const [emailError, setEmailError] = useState('')
  const [codeSent, setCodeSent] = useState(false)
  const [code, setCode] = useState('')
  const [countdown, setCountdown] = useState(0)
  const [registerToken, setRegisterToken] = useState('')
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    if (countdown <= 0) return
    const t = setTimeout(() => setCountdown((n) => n - 1), 1000)
    return () => clearTimeout(t)
  }, [countdown])

  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<CompleteValues>({
    resolver: zodResolver(completeSchema),
    defaultValues: { username: '', password: '', confirm: '' },
  })

  function finishLogin(me: { username: string; isSuper: boolean }) {
    auth.setUser(me)
    queryClient.setQueryData(['auth', 'me'], me)
    toast.success(`欢迎，${me.username}`)
    navigate({ href: safeRedirect(redirectTo), replace: true })
  }

  async function sendCode() {
    const parsed = emailSchema.safeParse(email)
    if (!parsed.success) {
      setEmailError(parsed.error.issues[0].message)
      return
    }
    setEmailError('')
    setLoading(true)
    try {
      await authApi.sendRegisterCode(parsed.data)
      setCodeSent(true)
      setCountdown(RESEND_SECONDS)
      toast.success('验证码已发送，请查收邮件')
    } catch (e) {
      toast.error(errorMessage(e))
    } finally {
      setLoading(false)
    }
  }

  async function verify(value: string) {
    setLoading(true)
    try {
      const res = await authApi.verifyRegisterCode(email.trim(), value)
      if (res.isNewUser && res.registerToken) {
        setRegisterToken(res.registerToken)
      } else if (res.me) {
        finishLogin(res.me)
      }
    } catch (e) {
      toast.error(errorMessage(e))
    } finally {
      setLoading(false)
    }
  }

  async function onComplete(values: CompleteValues) {
    setLoading(true)
    try {
      finishLogin(await authApi.completeRegistration(registerToken, values.username, values.password))
    } catch (e) {
      toast.error(errorMessage(e))
    } finally {
      setLoading(false)
    }
  }

  // 步骤 2：新邮箱完善用户名与密码
  if (registerToken) {
    return (
      <form onSubmit={handleSubmit(onComplete)} className='grid gap-4'>
        <p className='text-sm text-muted-foreground'>邮箱 {email.trim()} 验证通过，请设置用户名和密码。</p>
        <Field label='用户名' error={errors.username?.message}>
          <Input autoComplete='username' {...register('username')} />
        </Field>
        <Field label='密码' error={errors.password?.message}>
          <PasswordInput placeholder='至少 8 位' autoComplete='new-password' {...register('password')} />
        </Field>
        <Field label='确认密码' error={errors.confirm?.message}>
          <PasswordInput autoComplete='new-password' {...register('confirm')} />
        </Field>
        <Button type='submit' disabled={loading}>
          {loading ? <Loader2 className='animate-spin' /> : <UserPlus />}
          完成注册
        </Button>
      </form>
    )
  }

  // 步骤 1：邮箱 + 验证码
  return (
    <div className='grid gap-4'>
      <Field label='邮箱' error={emailError}>
        <Input
          type='email'
          placeholder='name@example.com'
          autoComplete='email'
          value={email}
          onChange={(e) => setEmail(e.target.value)}
        />
      </Field>
      <Button type='button' onClick={sendCode} disabled={loading || countdown > 0}>
        {loading && !codeSent ? <Loader2 className='animate-spin' /> : null}
        {countdown > 0 ? `重新发送(${countdown}s)` : codeSent ? '重新发送验证码' : '发送验证码'}
      </Button>
      {codeSent && (
        <Field label='验证码'>
          <InputOTP
            maxLength={CODE_LENGTH}
            value={code}
            onChange={setCode}
            onComplete={verify}
            disabled={loading}
            containerClassName='justify-center'
          >
            <InputOTPGroup>
              {Array.from({ length: CODE_LENGTH }, (_, i) => (
                <InputOTPSlot key={i} index={i} />
              ))}
            </InputOTPGroup>
          </InputOTP>
        </Field>
      )}
    </div>
  )
}
