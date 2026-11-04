import { Link, useSearch } from '@tanstack/react-router'
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { AuthLayout } from '../auth-layout'
import { useInviteEmail } from '../use-invite-email'
import { SignUpForm } from './components/sign-up-form'

export function SignUp() {
  const { email: emailParam, redirect } = useSearch({ from: '/(auth)/sign-up' })
  const email = useInviteEmail(emailParam, redirect)

  return (
    <AuthLayout>
      <Card className='w-[min(26rem,calc(100vw-2rem))] max-w-none gap-4'>
        <CardHeader>
          <CardTitle className='text-lg tracking-tight'>注册 / 邮箱登录</CardTitle>
          <CardDescription>
            输入邮箱获取验证码。已注册邮箱将直接登录，新邮箱将引导你完成注册并自动创建个人工作空间。
          </CardDescription>
        </CardHeader>
        <CardContent>
          <SignUpForm key={email ?? ''} defaultEmail={email} redirectTo={redirect} />
        </CardContent>
        <CardFooter className='justify-center text-sm text-muted-foreground'>
          已有账号？
          <Link to='/sign-in' search={{ redirect, email }} className='ms-1 underline underline-offset-4 hover:text-primary'>
            去登录
          </Link>
        </CardFooter>
      </Card>
    </AuthLayout>
  )
}
