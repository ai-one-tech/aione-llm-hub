import { useEffect, useRef, useState } from 'react'
import { AxiosError } from 'axios'
import { ArrowLeft, Check, Circle, Loader2, X } from 'lucide-react'
import { setupApi } from '@/api/client'
import type { ExistingDataAction, SetupStatus } from '@/api/types'
import { errorMessage } from '@/lib/handle-server-error'
import { Button } from '@/components/ui/button'
import { toDatabaseInput, toEmailInput, type SetupFormValues } from '../schema'

const allPhases = [
  { key: 'validating', label: '校验数据库' },
  { key: 'connecting', label: '连接数据库' },
  { key: 'resetting', label: '清空现有数据' },
  { key: 'migrating', label: '执行数据库迁移' },
  { key: 'seeding', label: '创建超级管理员' },
  { key: 'persisting', label: '保存配置' },
  { key: 'activating', label: '切换为正常模式' },
] as const

// 仅「清空」时有清空阶段；「跳过」不创建管理员，沿用库内现有账号
const phasesFor = (action?: ExistingDataAction) =>
  allPhases
    .filter((p) => p.key !== 'resetting' || action === 'reset')
    .map((p) => (p.key === 'seeding' && action === 'skip' ? { ...p, label: '跳过创建管理员（沿用现有账号）' } : p))

type Props = {
  values: SetupFormValues
  existingAction?: ExistingDataAction
  resetConfirm?: string
  onBack: () => void
  onDone: () => void
}

export function ProgressStep({ values, existingAction, resetConfirm, onBack, onDone }: Props) {
  const phases = phasesFor(existingAction)
  const [status, setStatus] = useState<SetupStatus | null>(null)
  const [error, setError] = useState<string | null>(null)
  const started = useRef(false)
  const timer = useRef<ReturnType<typeof setInterval> | null>(null)
  const onDoneRef = useRef(onDone)
  useEffect(() => {
    onDoneRef.current = onDone
  })

  function stop() {
    if (timer.current) clearInterval(timer.current)
    timer.current = null
  }

  async function poll() {
    try {
      const s = await setupApi.status()
      setStatus(s)
      if (s.initialized || s.state === 'done') {
        stop()
        onDoneRef.current()
      } else if (s.state === 'failed') {
        stop()
      }
    } catch {
      // 切换瞬间或网络抖动：忽略单次失败，继续轮询
    }
  }

  useEffect(() => {
    if (started.current) return
    started.current = true
    void (async () => {
      try {
        await setupApi.initialize(
          {
            ...toDatabaseInput(values),
            adminUsername: values.adminUsername.trim(),
            adminPassword: values.adminPassword,
            sessionSecret: values.sessionSecret.trim() || undefined,
            email: toEmailInput(values),
            existingDataAction: existingAction,
            resetConfirm,
          },
          values.token.trim() || undefined
        )
      } catch (e) {
        // 409：已有初始化在执行（如刷新页面后重入），直接轮询即可
        if (!(e instanceof AxiosError && e.response?.status === 409)) {
          setError(errorMessage(e))
          return
        }
      }
      void poll()
      timer.current = setInterval(poll, 1000)
    })()
    return stop
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const failed = error != null || status?.state === 'failed'
  const current = phases.findIndex((p) => p.key === status?.phase)

  return (
    <div className='grid gap-6'>
      <ul className='grid gap-2' data-testid='setup-phases'>
        {phases.map((p, i) => {
          const isCurrent = i === current
          const isDone = current > i
          return (
            <li key={p.key} className='flex items-center gap-3 rounded-md border p-3 text-sm'>
              {failed && isCurrent ? (
                <X className='size-4 text-destructive' />
              ) : isDone ? (
                <Check className='size-4 text-green-600' />
              ) : isCurrent ? (
                <Loader2 className='size-4 animate-spin' />
              ) : (
                <Circle className='size-4 text-muted-foreground' />
              )}
              <span>
                {p.label}
                {p.key === 'migrating' && isCurrent && status && status.migrationTotal > 0 && (
                  <span className='ms-2 text-muted-foreground'>
                    {status.migrationApplied} / {status.migrationTotal}
                  </span>
                )}
              </span>
            </li>
          )
        })}
      </ul>

      {failed && (
        <div className='grid gap-3'>
          <p className='rounded-md border border-destructive/40 p-3 text-sm text-destructive'>
            {error ?? status?.message ?? '初始化失败'}
          </p>
          <Button type='button' variant='outline' className='justify-self-start' onClick={onBack}>
            <ArrowLeft />
            返回修改
          </Button>
        </div>
      )}
    </div>
  )
}
