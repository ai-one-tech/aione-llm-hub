import { useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { CircleCheck, Loader2 } from 'lucide-react'
import { setupApi } from '@/api/client'
import type { ExistingDataAction } from '@/api/types'
import { markSetupDone } from '@/lib/setup-status'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { cn } from '@/lib/utils'
import { AuthLayout } from '../auth/auth-layout'
import { CheckStep } from './components/check-step'
import { ConfigStep } from './components/config-step'
import { ProgressStep } from './components/progress-step'
import type { SetupFormValues } from './schema'

type Step = 'config' | 'check' | 'init' | 'done'

const steps: { key: Step; label: string }[] = [
  { key: 'config', label: '配置' },
  { key: 'check', label: '检测' },
  { key: 'init', label: '初始化' },
  { key: 'done', label: '完成' },
]

export function Setup() {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { data: status } = useQuery({
    queryKey: ['setup', 'status'],
    queryFn: setupApi.status,
    refetchOnWindowFocus: false,
  })
  const [step, setStep] = useState<Step>('config')
  // 向导输入（含密码、令牌）只保存在组件内存里，不写入任何浏览器存储
  const [values, setValues] = useState<SetupFormValues | null>(null)
  // 目标库已初始化时的选择（清空需携带库名确认），随初始化请求提交
  const [existing, setExisting] = useState<{ action?: ExistingDataAction; confirm?: string }>({})
  const idx = steps.findIndex((s) => s.key === step)

  function finish() {
    markSetupDone()
    setStep('done')
  }

  function enterHome() {
    queryClient.removeQueries({ queryKey: ['setup'] })
    navigate({ to: '/', replace: true })
  }

  return (
    <AuthLayout>
      <Card className='w-[min(40rem,calc(100vw-2rem))] max-w-none gap-4'>
        <CardHeader>
          <CardTitle className='text-lg tracking-tight'>首次安装向导</CardTitle>
          <CardDescription>设置超级管理员与数据库，完成后即可使用 LLM 网关管理后台</CardDescription>
          <ol className='mt-2 flex items-center gap-2 text-xs'>
            {steps.map((s, i) => (
              <li key={s.key} className='flex items-center gap-2'>
                <span
                  className={cn(
                    'flex size-5 items-center justify-center rounded-full border',
                    i <= idx ? 'border-primary bg-primary text-primary-foreground' : 'text-muted-foreground'
                  )}
                >
                  {i + 1}
                </span>
                <span className={i === idx ? 'font-medium' : 'text-muted-foreground'}>{s.label}</span>
                {i < steps.length - 1 && <span className='h-px w-6 bg-border' />}
              </li>
            ))}
          </ol>
        </CardHeader>
        <CardContent>
          {!status ? (
            <p className='flex items-center gap-2 text-sm text-muted-foreground'>
              <Loader2 className='size-4 animate-spin' />
              正在读取安装状态…
            </p>
          ) : (
            <>
              {step === 'config' && (
                <ConfigStep
                  status={status}
                  initial={values}
                  onNext={(v) => {
                    setValues(v)
                    setStep('check')
                  }}
                />
              )}
              {step === 'check' && values && (
                <CheckStep values={values} onBack={() => setStep('config')} onStart={(action, confirm) => {
                    setExisting({ action, confirm })
                    setStep('init')
                  }}
                />
              )}
              {step === 'init' && values && (
                <ProgressStep values={values} existingAction={existing.action} resetConfirm={existing.confirm} onBack={() => setStep('config')} onDone={finish} />
              )}
              {step === 'done' && (
                <div className='grid justify-items-center gap-4 py-6 text-center'>
                  <CircleCheck className='size-12 text-green-600' />
                  <div className='grid gap-1'>
                    <p className='text-base font-medium'>初始化完成</p>
                    <p className='text-sm text-muted-foreground'>请使用刚设置的超级管理员账号登录</p>
                  </div>
                  <Button onClick={enterHome}>进入首页</Button>
                </div>
              )}
            </>
          )}
        </CardContent>
      </Card>
    </AuthLayout>
  )
}
