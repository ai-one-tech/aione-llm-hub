import { useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Loader2, Lock, UserCog } from 'lucide-react'
import { toast } from 'sonner'
import { authApi } from '@/api/client'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/form-field'
import { PageShell } from '@/components/page-shell'
import { PasswordInput } from '@/components/password-input'
import { cn } from '@/lib/utils'

type Tab = 'profile' | 'password'

const TABS: { key: Tab; label: string; icon: typeof UserCog }[] = [
  { key: 'profile', label: '个人资料', icon: UserCog },
  { key: 'password', label: '修改密码', icon: Lock },
]

function Section({ title, desc, children }: { title: string; desc: string; children: React.ReactNode }) {
  return (
    <div className='min-w-0 flex-1 space-y-6'>
      <div className='border-b pb-4'>
        <h3 className='text-lg font-medium'>{title}</h3>
        <p className='text-sm text-muted-foreground'>{desc}</p>
      </div>
      {children}
    </div>
  )
}

function ProfileTab() {
  const { data, isLoading } = useQuery({ queryKey: ['auth', 'me'], queryFn: authApi.me })
  const rows: [string, React.ReactNode][] = [
    ['用户名', data?.username],
    ['邮箱', data?.email || '—'],
    ['角色', data && <Badge variant='secondary'>{data.isSuper ? 'admin' : 'member'}</Badge>],
    ['用户 ID', data?.userId],
    ['登录有效至', data?.expiresAt ? new Date(data.expiresAt).toLocaleString() : '—'],
  ]
  return (
    <Section title='个人资料' desc='查看当前登录账户的基本信息。'>
      {isLoading ? (
        <p className='text-muted-foreground'>加载中…</p>
      ) : (
        <dl className='max-w-2xl divide-y rounded-lg border text-sm'>
          {rows.map(([k, v]) => (
            <div key={k} className='grid grid-cols-[140px_1fr] items-center px-4 py-3'>
              <dt className='text-muted-foreground'>{k}</dt>
              <dd className='break-all'>{v}</dd>
            </div>
          ))}
        </dl>
      )}
    </Section>
  )
}

function PasswordTab() {
  const [oldPw, setOldPw] = useState('')
  const [newPw, setNewPw] = useState('')
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState<{ old?: string; new?: string; confirm?: string }>({})

  const save = useMutation({
    mutationFn: () => authApi.changePassword(oldPw, newPw),
    onSuccess: () => {
      toast.success('密码已修改')
      setOldPw('')
      setNewPw('')
      setConfirm('')
    },
  })

  const submit = () => {
    const e: typeof error = {}
    if (!oldPw) e.old = '请输入当前密码'
    if (newPw.length < 8 || newPw.length > 72) e.new = '密码长度需为 8~72 位'
    else if (newPw === oldPw) e.new = '新密码不能与当前密码相同'
    if (confirm !== newPw) e.confirm = '两次输入的新密码不一致'
    setError(e)
    if (Object.keys(e).length === 0) save.mutate()
  }

  return (
    <Section title='修改密码' desc='修改当前账号的登录密码，需验证当前密码。'>
      <form
        className='max-w-md space-y-4'
        onSubmit={(ev) => {
          ev.preventDefault()
          submit()
        }}
      >
        <Field label='当前密码' required error={error.old}>
          <PasswordInput autoComplete='current-password' value={oldPw} onChange={(e) => setOldPw(e.target.value)} />
        </Field>
        <Field label='新密码' required error={error.new} hint='8~72 位'>
          <PasswordInput autoComplete='new-password' value={newPw} onChange={(e) => setNewPw(e.target.value)} />
        </Field>
        <Field label='确认新密码' required error={error.confirm}>
          <PasswordInput autoComplete='new-password' value={confirm} onChange={(e) => setConfirm(e.target.value)} />
        </Field>
        <Button type='submit' disabled={save.isPending}>
          {save.isPending && <Loader2 className='animate-spin' />}保存
        </Button>
      </form>
    </Section>
  )
}

export function Account() {
  const [tab, setTab] = useState<Tab>('profile')
  return (
    <PageShell title='设置' description='管理您的账户设置。'>
      <div className='flex flex-col gap-6 lg:flex-row lg:gap-12'>
        <nav aria-label='账户设置' className='flex shrink-0 gap-1 lg:w-56 lg:flex-col'>
          {TABS.map(({ key, label, icon: Icon }) => (
            <button
              key={key}
              type='button'
              onClick={() => setTab(key)}
              className={cn(
                'flex items-center gap-2 rounded-md px-3 py-2 text-start text-sm font-medium transition-colors hover:bg-muted',
                tab === key && 'bg-muted'
              )}
            >
              <Icon className='size-4' />
              {label}
            </button>
          ))}
        </nav>
        {tab === 'profile' ? <ProfileTab /> : <PasswordTab />}
      </div>
    </PageShell>
  )
}
