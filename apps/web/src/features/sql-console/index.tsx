import { useMemo, useRef, useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Copy, Play, RefreshCw, Square, Table2 } from 'lucide-react'
import { toast } from 'sonner'
import { sqlApi } from '@/api/client'
import type { SqlExecResult } from '@/api/types'
import { copyText } from '@/lib/clipboard'
import { errorMessage } from '@/lib/handle-server-error'
import { cn } from '@/lib/utils'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { PageShell } from '@/components/page-shell'

// 列出业务表/视图（排除系统 schema 与分区子表）
const LIST_TABLES_SQL = `SELECT n.nspname AS schema, c.relname AS name, c.relkind AS kind
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('r','p','v','m') AND NOT c.relispartition
  AND n.nspname NOT IN ('pg_catalog','information_schema','pg_toast')
ORDER BY n.nspname, c.relname`

const quoteIdent = (s: string) => `"${s.replace(/"/g, '""')}"`

function TableList({
  onPick,
}: {
  onPick: (schema: string, name: string) => void
}) {
  const [filter, setFilter] = useState('')
  const [active, setActive] = useState('')
  const q = useQuery({
    queryKey: ['sql-console', 'tables'],
    queryFn: () => sqlApi.exec(LIST_TABLES_SQL),
  })
  const items = useMemo(() => {
    const kw = filter.trim().toLowerCase()
    return (q.data?.rows ?? [])
      .map((r) => ({ schema: r[0] ?? '', name: r[1] ?? '', kind: r[2] ?? 'r' }))
      .filter((t) => !kw || t.name.toLowerCase().includes(kw))
  }, [q.data, filter])

  return (
    <Card className='flex h-[calc(100vh-12rem)] min-h-[320px] flex-col overflow-hidden'>
      <CardContent className='flex min-h-0 flex-1 flex-col gap-2 pt-6'>
        <div className='flex items-center gap-2'>
          <Input
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder='搜索表名'
            className='h-8'
          />
          <Button
            size='icon'
            variant='ghost'
            className='h-8 w-8 shrink-0'
            title='刷新'
            onClick={() => q.refetch()}
          >
            <RefreshCw
              className={cn('h-4 w-4', q.isFetching && 'animate-spin')}
            />
          </Button>
        </div>
        <div className='text-xs text-muted-foreground'>
          共 {items.length} 张表（点击查询前 100 行）
        </div>
        <div className='min-h-0 flex-1 [scrollbar-width:thin] space-y-0.5 overflow-y-scroll pe-1'>
          {q.isError && (
            <div className='text-sm text-destructive'>
              {errorMessage(q.error)}
            </div>
          )}
          {items.map((t) => {
            const key = `${t.schema}.${t.name}`
            const label = t.schema === 'public' ? t.name : key
            return (
              <div
                key={key}
                className={cn(
                  'group flex items-center rounded hover:bg-muted',
                  active === key && 'bg-muted font-medium'
                )}
              >
                <button
                  type='button'
                  title={key}
                  onClick={() => {
                    setActive(key)
                    onPick(t.schema, t.name)
                  }}
                  className='flex min-w-0 flex-1 items-center gap-2 px-2 py-1 text-start text-sm'
                >
                  <Table2 className='h-3.5 w-3.5 shrink-0 text-muted-foreground' />
                  <span className='truncate'>{label}</span>
                  {t.kind !== 'r' && t.kind !== 'p' && (
                    <Badge
                      variant='outline'
                      className='ms-auto px-1 text-[10px]'
                    >
                      视图
                    </Badge>
                  )}
                </button>
                <Button
                  type='button'
                  size='icon'
                  variant='ghost'
                  className='me-1 h-6 w-6 shrink-0'
                  title='复制表名'
                  onClick={async () => {
                    if (await copyText(label)) toast.success(`已复制：${label}`)
                    else toast.error('复制失败')
                  }}
                >
                  <Copy className='h-3.5 w-3.5' />
                </Button>
              </div>
            )
          })}
        </div>
      </CardContent>
    </Card>
  )
}

/** 单元格转 Excel 可直接粘贴的 TSV：含制表符/换行/双引号时加引号并转义；NULL 为空单元格。 */
function tsvCell(v: string | null): string {
  if (v == null) return ''
  return /[\t\r\n"]/.test(v) ? `"${v.replace(/"/g, '""')}"` : v
}

function toTsv(r: SqlExecResult, withHeader: boolean): string {
  const lines = r.rows.map((row) => row.map(tsvCell).join('\t'))
  if (withHeader) lines.unshift(r.columns.map(tsvCell).join('\t'))
  return lines.join('\n')
}

function ResultTable({ r }: { r: SqlExecResult }) {
  const copy = async (withHeader: boolean) => {
    if (await copyText(toTsv(r, withHeader)))
      toast.success('已复制，可直接粘贴到 Excel')
    else toast.error('复制失败，请手动选中表格内容复制')
  }
  return (
    <div className='space-y-2'>
      <div className='flex flex-wrap items-center gap-2 text-sm text-muted-foreground'>
        <span>
          {r.rows.length} 行 · {r.columns.length} 列 · {r.elapsedMs} ms
        </span>
        {r.truncated && (
          <Badge variant='destructive'>
            结果已截断，仅显示前 {r.rows.length} 行
          </Badge>
        )}
        <div className='ms-auto flex gap-2'>
          <Button size='sm' variant='outline' onClick={() => copy(true)}>
            <Copy className='me-1 h-3.5 w-3.5' />
            复制（含表头）
          </Button>
          <Button size='sm' variant='outline' onClick={() => copy(false)}>
            <Copy className='me-1 h-3.5 w-3.5' />
            复制（仅数据）
          </Button>
        </div>
      </div>
      <div className='max-h-[60vh] overflow-auto rounded-md border'>
        <table className='w-full border-collapse text-sm'>
          <thead className='sticky top-0 bg-muted'>
            <tr>
              <th className='border-e border-b px-2 py-1.5 text-end font-normal text-muted-foreground select-none'>
                #
              </th>
              {r.columns.map((c, i) => (
                <th
                  key={i}
                  className='border-e border-b px-2 py-1.5 text-start font-medium whitespace-nowrap'
                >
                  {c}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {r.rows.length === 0 && (
              <tr>
                <td
                  colSpan={r.columns.length + 1}
                  className='px-2 py-6 text-center text-muted-foreground'
                >
                  无数据
                </td>
              </tr>
            )}
            {r.rows.map((row, ri) => (
              <tr key={ri} className='hover:bg-muted/50'>
                <td className='border-e border-b px-2 py-1 text-end text-muted-foreground select-none'>
                  {ri + 1}
                </td>
                {row.map((v, ci) => (
                  <td
                    key={ci}
                    className='max-w-[480px] border-e border-b px-2 py-1 font-mono text-xs break-all whitespace-pre-wrap select-text'
                  >
                    {v == null ? (
                      <span className='text-muted-foreground italic select-none'>
                        NULL
                      </span>
                    ) : (
                      v
                    )}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}

export function SqlConsole() {
  const [sql, setSql] = useState('')
  const abortRef = useRef<AbortController | null>(null)
  const m = useMutation({
    mutationFn: (s: string) => {
      const ac = new AbortController()
      abortRef.current = ac
      return sqlApi.exec(s, ac.signal)
    },
  })

  // 中止请求：服务端随之取消正在执行的语句并回滚事务
  const stop = () => {
    abortRef.current?.abort()
    abortRef.current = null
    m.reset()
    toast.info('已停止执行')
  }
  const run = () => {
    if (!sql.trim() || m.isPending) return
    m.mutate(sql)
  }
  const r = m.data

  const pickTable = (schema: string, name: string) => {
    const s = `SELECT * FROM ${quoteIdent(schema)}.${quoteIdent(name)} LIMIT 100;`
    setSql(s)
    if (m.isPending) stop()
    m.mutate(s)
  }

  return (
    <PageShell
      title='数据库管理'
      description='直接对业务库执行单条 SQL（事务内执行，失败自动回滚）。仅超级管理员可用，所有执行都会记录到服务日志。'
    >
      <div className='grid items-start gap-4 lg:grid-cols-[18rem_minmax(0,1fr)]'>
        <TableList onPick={pickTable} />
        <div className='min-w-0 space-y-4'>
          <Alert variant='destructive'>
            <AlertTitle>谨慎操作</AlertTitle>
            <AlertDescription>
              INSERT / UPDATE / DELETE / DDL
              会立即提交到生产数据。修改数据前建议先用 SELECT
              确认范围，并做好备份。
            </AlertDescription>
          </Alert>
          <Card>
            <CardContent className='space-y-3 pt-6'>
              <Textarea
                value={sql}
                onChange={(e) => setSql(e.target.value)}
                onKeyDown={(e) => {
                  if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
                    e.preventDefault()
                    run()
                  }
                }}
                rows={8}
                spellCheck={false}
                placeholder='SELECT * FROM scene LIMIT 10;'
                className='font-mono text-sm'
              />
              <div className='flex items-center gap-3'>
                {m.isPending ? (
                  <Button variant='destructive' onClick={stop}>
                    <Square className='me-1 h-4 w-4' />
                    停止
                  </Button>
                ) : (
                  <Button onClick={run} disabled={!sql.trim()}>
                    <Play className='me-1 h-4 w-4' />
                    执行
                  </Button>
                )}
                <span className='text-xs text-muted-foreground'>
                  Ctrl / ⌘ + Enter 执行 · 仅支持单条语句 · 超时 30 秒 · 最多返回
                  5000 行
                </span>
              </div>
            </CardContent>
          </Card>

          {m.isError && (
            <Alert variant='destructive'>
              <AlertTitle>执行失败</AlertTitle>
              <AlertDescription className='font-mono whitespace-pre-wrap'>
                {errorMessage(m.error)}
              </AlertDescription>
            </Alert>
          )}
          {r && !m.isError && (
            <Card>
              <CardContent className='pt-6'>
                {r.columns.length > 0 ? (
                  <ResultTable r={r} />
                ) : (
                  <div className='text-sm'>
                    <Badge variant='secondary'>{r.commandTag}</Badge>
                    <span className='ms-2 text-muted-foreground'>
                      影响 {r.affected} 行 · {r.elapsedMs} ms
                    </span>
                  </div>
                )}
              </CardContent>
            </Card>
          )}
        </div>
      </div>
    </PageShell>
  )
}
