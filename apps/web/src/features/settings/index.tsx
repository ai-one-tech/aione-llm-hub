import { useEffect, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AlertTriangle, Loader2 } from 'lucide-react'
import { toast } from 'sonner'
import { settingsApi } from '@/api/client'
import type { Setting } from '@/api/types'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { PageShell } from '@/components/page-shell'
import { cn } from '@/lib/utils'

const settingsKey = ['settings'] as const

const SOURCE_TEXT: Record<string, string> = {
  default: '默认值',
  dotenv: '.env 文件',
  file: '设置文件',
  env: '环境变量',
}

function ModeBadge({ s }: { s: Setting }) {
  if (s.mode === 'hot') return <Badge variant='secondary'>即时生效</Badge>
  if (s.mode === 'restart') return <Badge variant='outline'>需重启</Badge>
  return <Badge variant='outline'>只读</Badge>
}

type RowProps = {
  s: Setting
  draft: string | undefined
  editingSecret: boolean
  onChange: (v: string) => void
  onEditSecret: () => void
}

function Control({ s, draft, editingSecret, onChange, onEditSecret }: RowProps) {
  const value = draft ?? s.value
  if (s.readOnly) return <Input value={s.value} disabled />
  if (s.sensitive) {
    if (!editingSecret) {
      return (
        <div className='flex gap-2'>
          <Input value={s.value || '未设置'} disabled className='font-mono' />
          <Button type='button' variant='outline' onClick={onEditSecret}>修改</Button>
        </div>
      )
    }
    return (
      <Input
        autoFocus
        type={s.kind === 'secret' && s.key === 'SESSION_SECRET' ? 'password' : 'text'}
        autoComplete='off'
        placeholder='请输入完整的新值'
        value={value === s.value ? '' : value}
        onChange={(e) => onChange(e.target.value)}
        className='font-mono'
      />
    )
  }
  if (s.kind === 'bool') {
    return <Switch checked={value === 'true'} onCheckedChange={(c) => onChange(String(c))} />
  }
  if (s.kind === 'enum') {
    return (
      <Select value={value} onValueChange={onChange}>
        <SelectTrigger className='w-48'><SelectValue /></SelectTrigger>
        <SelectContent>
          {s.options.map((o) => <SelectItem key={o} value={o}>{o}</SelectItem>)}
        </SelectContent>
      </Select>
    )
  }
  return (
    <Input
      inputMode={s.kind === 'int' ? 'numeric' : undefined}
      value={value}
      onChange={(e) => onChange(e.target.value)}
    />
  )
}

const groupAnchor = (g: string) => `settings-group-${g}`

/** 左侧分组导航：点击平滑滚动到对应分组，滚动时高亮当前所在分组。 */
function GroupNav({ groups, scrollRef }: { groups: string[]; scrollRef: React.RefObject<HTMLDivElement | null> }) {
  const [active, setActive] = useState<string | undefined>(groups[0])
  const groupsKey = groups.join('\n')

  useEffect(() => {
    const list = groupsKey ? groupsKey.split('\n') : []
    if (list.length === 0) return
    const visible = new Set<string>()
    const io = new IntersectionObserver(
      (entries) => {
        entries.forEach((e) => (e.isIntersecting ? visible.add(e.target.id) : visible.delete(e.target.id)))
        const first = list.find((g) => visible.has(groupAnchor(g)))
        if (first) setActive(first)
      },
      { root: scrollRef.current, rootMargin: '0px 0px -60% 0px' }
    )
    list.forEach((g) => {
      const el = document.getElementById(groupAnchor(g))
      if (el) io.observe(el)
    })
    return () => io.disconnect()
  }, [groupsKey, scrollRef])

  const go = (g: string) => {
    setActive(g)
    document.getElementById(groupAnchor(g))?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }

  return (
    <nav aria-label='设置分组' className='hidden w-40 shrink-0 lg:block'>
      <ul className='space-y-1'>
        {groups.map((g) => (
          <li key={g}>
            <button
              type='button'
              onClick={() => go(g)}
              className={cn(
                'w-full rounded-md px-3 py-1.5 text-start text-sm transition-colors hover:bg-muted',
                active === g ? 'bg-muted font-medium text-foreground' : 'text-muted-foreground'
              )}
            >
              {g}
            </button>
          </li>
        ))}
      </ul>
    </nav>
  )
}

export function Settings() {
  const qc = useQueryClient()
  const { data, isLoading } = useQuery({ queryKey: settingsKey, queryFn: settingsApi.list })
  const [draft, setDraft] = useState<Record<string, string>>({})
  const [editing, setEditing] = useState<Record<string, boolean>>({})
  const scrollRef = useRef<HTMLDivElement>(null)

  // 仅提交被修改的项；敏感项只有进入“修改”状态并填写了新值才提交
  const changes = Object.fromEntries(
    (data?.items ?? [])
      .filter((s) => draft[s.key] !== undefined && draft[s.key] !== s.value && draft[s.key].trim() !== '')
      .map((s) => [s.key, draft[s.key]])
  )
  const dirty = Object.keys(changes).length > 0

  const save = useMutation({
    mutationFn: () => settingsApi.update(changes),
    onSuccess: (res) => {
      qc.setQueryData(settingsKey, res)
      setDraft({})
      setEditing({})
      toast.success(res.pendingRestart.length > 0 ? '已保存，部分参数需重启后生效' : '已保存并生效')
    },
  })

  const groups: string[] = []
  data?.items.forEach((s) => { if (!groups.includes(s.group)) groups.push(s.group) })

  return (
    <PageShell
      fixed
      title='系统设置'
      description='查看并调整系统运行参数；修改保存到设置文件，优先级低于环境变量。'
      actions={
        <>
          <Button variant='outline' disabled={!dirty} onClick={() => { setDraft({}); setEditing({}) }}>重置</Button>
          <Button disabled={!dirty || save.isPending} onClick={() => save.mutate()}>
            {save.isPending && <Loader2 className='animate-spin' />}保存
          </Button>
        </>
      }
    >
      {isLoading && <p className='text-muted-foreground'>加载中…</p>}
      {data && (data.pendingRestart.length > 0 || data.notices.length > 0) && (
        <Alert className='mb-4 shrink-0'>
          <AlertTriangle />
          <AlertTitle>以下参数已保存，重启服务后生效</AlertTitle>
          <AlertDescription>
            <p className='font-mono'>{data.pendingRestart.join('、')}</p>
            {data.notices.map((n) => <p key={n}>{n}</p>)}
          </AlertDescription>
        </Alert>
      )}
      <div className='flex min-h-0 flex-1 gap-6'>
        <GroupNav groups={groups} scrollRef={scrollRef} />
        <div ref={scrollRef} className='min-w-0 flex-1 space-y-6 overflow-y-auto pb-4'>
          {groups.map((g) => (
            <Card key={g} id={groupAnchor(g)} className='scroll-mt-4'>
              <CardHeader><CardTitle>{g}</CardTitle></CardHeader>
              <CardContent className='space-y-5'>
                {data?.items.filter((s) => s.group === g).map((s) => (
                  <div key={s.key} className='grid gap-2 md:grid-cols-[320px_1fr] md:items-start'>
                    <div className='space-y-1'>
                      <div className='font-mono text-sm font-medium'>{s.key}</div>
                      <div className='text-xs text-muted-foreground'>{s.label}</div>
                      <div className='flex flex-wrap gap-1'>
                        <ModeBadge s={s} />
                        <Badge variant='outline'>来源：{SOURCE_TEXT[s.source] ?? s.source}</Badge>
                        {s.pendingRestart && <Badge variant='destructive'>待重启生效</Badge>}
                      </div>
                    </div>
                    <div className='space-y-1'>
                      <Control
                        s={s}
                        draft={draft[s.key]}
                        editingSecret={!!editing[s.key]}
                        onChange={(v) => setDraft((d) => ({ ...d, [s.key]: v }))}
                        onEditSecret={() => setEditing((e) => ({ ...e, [s.key]: true }))}
                      />
                      {s.locked && <p className='text-xs text-muted-foreground'>由环境变量控制，需在部署侧修改</p>}
                      {s.sensitive && !s.readOnly && editing[s.key] && (
                        <p className='text-xs text-muted-foreground'>当前为脱敏显示，修改需重新输入完整值；留空则不修改</p>
                      )}
                    </div>
                  </div>
                ))}
              </CardContent>
            </Card>
          ))}
        </div>
      </div>
    </PageShell>
  )
}
