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
import { UserAuthForm } from './components/user-auth-form'

export function SignIn() {
  const { redirect, email: emailParam } = useSearch({ from: '/(auth)/sign-in' })
  const email = useInviteEmail(emailParam, redirect)

  return (
    <AuthLayout>
      <Card className='w-[min(26rem,calc(100vw-2rem))] max-w-none gap-4'>
        <CardHeader>
          <CardTitle className='text-lg tracking-tight'>登录</CardTitle>
          <CardDescription>使用用户名或邮箱登录 LLM 网关管理后台</CardDescription>
        </CardHeader>
        <CardContent>
          {email && (
            <p className='mb-4 rounded-md bg-muted px-3 py-2 text-sm text-muted-foreground'>
              邀请邮箱 {email} 已填入下方，可直接用邮箱和密码登录。若还没有账号，可
              <Link to='/sign-up' search={{ redirect, email }} className='mx-1 underline underline-offset-4 hover:text-primary'>
                用邮箱验证码登录/注册
              </Link>
              。
            </p>
          )}
          <UserAuthForm key={email ?? ''} redirectTo={redirect} defaultIdentifier={email} />
        </CardContent>
        <CardFooter className='justify-center text-sm text-muted-foreground'>
          没有账号？
          <Link to='/sign-up' search={{ redirect, email }} className='ms-1 underline underline-offset-4 hover:text-primary'>
            去注册
          </Link>
        </CardFooter>
      </Card>
    </AuthLayout>
  )
}
