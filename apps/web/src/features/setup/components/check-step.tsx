import { useEffect, useRef, useState } from 'react'
import { ArrowLeft, Check, Loader2, RefreshCw, TriangleAlert, X } from 'lucide-react'
import { setupApi } from '@/api/client'
import type { ExistingDataAction, SetupTestResult } from '@/api/types'
import { errorMessage } from '@/lib/handle-server-error'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { toDatabaseInput, type SetupFormValues } from '../schema'

const names: Record<string, string> = {
  connection: '连接与认证',
  version: '数据库版本',
  role: '账号类型（行级安全）',
  privilege: '建表权限',
  state: '目标库状态',
  config: '配置目录可写',
}

type Props = {
  values: SetupFormValues
  onBack: () => void
  onStart: (action?: ExistingDataAction, confirm?: string) => void
}

export function CheckStep({ values, onBack, onStart }: Props) {
  const [loading, setLoading] = useState(true)
  const [result, setResult] = useState<SetupTestResult | null>(null)
  const [error, setError] = useState<string | null>(null)
  const started = useRef(false)
  // 目标库已初始化时用户的选择；清空需输入库名二次确认
  const [action, setAction] = useState<ExistingDataAction | null>(null)
  const [confirm, setConfirm] = useState('')

  async function run() {
    setLoading(true)
    setError(null)
    setResult(null)
    setAction(null)
    setConfirm('')
    try {
      setResult(await setupApi.testDatabase(toDatabaseInput(values), values.token.trim() || undefined))
    } catch (e) {
      setError(errorMessage(e))
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    if (started.current) return
    started.current = true
    void run()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // 目标库已初始化时必须先选择处理方式；选择清空还需输入正确的库名
  const canStart =
    !loading &&
    !!result?.ok &&
    (!result.existingData || action === 'skip' || (action === 'reset' && confirm === result.databaseName))

  // 主按钮文案随处理方式变化，避免「开始初始化」与「跳过」「清空」语义不符
  const startLabel = !result?.existingData
    ? '开始初始化'
    : action === 'skip'
      ? '跳过并继续'
      : action === 'reset'
        ? '清空并重新初始化'
        : '下一步'

  return (
    <div className='grid gap-6'>
      <div className='grid gap-3'>
        <h3 className='text-sm font-medium'>数据库检测</h3>
        {loading && (
          <p className='flex items-center gap-2 text-sm text-muted-foreground'>
            <Loader2 className='size-4 animate-spin' />
            正在检测数据库连通性与权限…
          </p>
        )}
        {error && <p className='rounded-md border border-destructive/40 p-3 text-sm text-destructive'>{error}</p>}
        {result && (
          <ul className='grid gap-2' data-testid='setup-checks'>
            {result.checks.map((c) => (
              <li key={c.name} className='flex items-start gap-3 rounded-md border p-3 text-sm'>
                <span className='mt-0.5'>
                  {c.status === 'pass' && <Check className='size-4 text-green-600' />}
                  {c.status === 'fail' && <X className='size-4 text-destructive' />}
                  {c.status === 'warn' && <TriangleAlert className='size-4 text-amber-500' />}
                </span>
                <span className='grid gap-0.5'>
                  <span className='font-medium'>{names[c.name] ?? c.name}</span>
                  <span className={c.status === 'fail' ? 'text-destructive' : 'text-muted-foreground'}>{c.message}</span>
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>

      {result?.existingData && (
        <div className='grid gap-3 rounded-md border border-amber-500/50 p-4' data-testid='setup-existing-data'>
          <h3 className='text-sm font-medium'>目标数据库已初始化，请选择处理方式</h3>
          <RadioGroup value={action ?? ''} onValueChange={(v) => setAction(v as ExistingDataAction)} className='gap-3'>
            <Label htmlFor='act-skip' className={`flex items-start gap-3 rounded-md border p-3 ${result.migrationDirty ? 'opacity-60' : ''}`}>
              <RadioGroupItem id='act-skip' value='skip' disabled={result.migrationDirty} className='mt-0.5' />
              <span className='grid gap-1'>
                <span>跳过数据库初始化</span>
                <span className='text-xs font-normal text-muted-foreground'>
                  {result.migrationDirty
                    ? '迁移处于 dirty 状态，无法跳过，请清空后重新初始化'
                    : '保留现有数据与管理员账号，不会创建上一步填写的管理员（仍会应用未执行的迁移）'}
                </span>
              </span>
            </Label>
            <Label htmlFor='act-reset' className='flex items-start gap-3 rounded-md border p-3'>
              <RadioGroupItem id='act-reset' value='reset' className='mt-0.5' />
              <span className='grid gap-1'>
                <span className='text-destructive'>清空所有数据并重新初始化</span>
                <span className='text-xs font-normal text-muted-foreground'>
                  删除该库中当前账号拥有的全部表与数据，然后重新迁移并创建上一步填写的管理员。此操作不可恢复
                </span>
              </span>
            </Label>
          </RadioGroup>
          {action === 'reset' && (
            <div className='grid gap-1.5'>
              <Label htmlFor='reset-confirm' className='text-sm'>
                请输入数据库名 <code className='rounded bg-muted px-1'>{result.databaseName}</code> 以确认清空
              </Label>
              <Input id='reset-confirm' autoComplete='off' value={confirm} onChange={(e) => setConfirm(e.target.value)} />
            </div>
          )}
        </div>
      )}

      <div className='flex items-center justify-between'>
        <Button type='button' variant='outline' onClick={onBack} disabled={loading}>
          <ArrowLeft />
          返回修改
        </Button>
        <div className='flex gap-2'>
          <Button type='button' variant='outline' onClick={run} disabled={loading}>
            <RefreshCw />
            重新检测
          </Button>
          <Button
            type='button'
            variant={action === 'reset' ? 'destructive' : 'default'}
            onClick={() => onStart(action ?? undefined, action === 'reset' ? confirm : undefined)}
            disabled={!canStart}
          >
            {startLabel}
          </Button>
        </div>
      </div>
    </div>
  )
}
