import { useState } from 'react'
import { Check, Copy } from 'lucide-react'
import { copyText } from '@/lib/clipboard'
import { Badge } from '@/components/ui/badge'

// 消息角色 tag 配色
export const ROLE_STYLE: Record<string, string> = {
  system: 'border-purple-300 bg-purple-100 text-purple-700 dark:border-purple-800 dark:bg-purple-950 dark:text-purple-300',
  user: 'border-blue-300 bg-blue-100 text-blue-700 dark:border-blue-800 dark:bg-blue-950 dark:text-blue-300',
  assistant: 'border-green-300 bg-green-100 text-green-700 dark:border-green-800 dark:bg-green-950 dark:text-green-300',
}

const isStructured = (v: unknown) => v !== null && typeof v === 'object'

/**
 * 把文本中的 JSON 格式化展示：整体是 JSON 对象/数组则缩进；
 * 多行且每行各是一个 JSON（流式事件 / SSE data 行）则逐行缩进、行间空一行；否则原样返回。
 */
export function prettyJson(text: string): string {
  const t = text.trim()
  if (!t || !/[{[]/.test(t[0] === 'd' ? t.slice(t.indexOf(':') + 1).trimStart()[0] ?? '' : t[0])) return text
  try {
    const v = JSON.parse(t)
    return isStructured(v) ? JSON.stringify(v, null, 2) : text
  } catch {
    // 继续尝试逐行
  }
  const lines = t.split('\n').filter((l) => l.trim() !== '')
  if (lines.length < 2) return text
  const out: string[] = []
  for (const line of lines) {
    const m = /^(data:\s*)?([{[].*)$/.exec(line.trim())
    if (!m) return text
    try {
      const v = JSON.parse(m[2])
      if (!isStructured(v)) return text
      out.push(`${m[1] ?? ''}${JSON.stringify(v, null, 2)}`)
    } catch {
      return text
    }
  }
  return out.join('\n\n')
}

/** 内容按 JSON 友好展示的 <pre>（非 JSON 原样）。 */
export function PrettyPre({ text, className }: { text: string; className?: string }) {
  return <pre className={className ?? 'text-xs break-words whitespace-pre-wrap'}>{prettyJson(text)}</pre>
}

export function CopyButton({ text }: { text: string }) {
  const [ok, setOk] = useState(false)
  return (
    <button
      type='button'
      className='text-muted-foreground hover:text-foreground'
      title='复制'
      onClick={async () => { if (await copyText(text)) { setOk(true); setTimeout(() => setOk(false), 1500) } }}
    >
      {ok ? <Check className='size-3.5' /> : <Copy className='size-3.5' />}
    </button>
  )
}

// 带标题与复制按钮的内容块；内容为空时显示 empty 提示
export function Panel({ label, text, empty = '-' }: { label: string; text?: string; empty?: string }) {
  return (
    <div className='space-y-1'>
      <div className='flex items-center justify-between text-xs text-muted-foreground'>
        <span>{label}</span>
        {text ? <CopyButton text={prettyJson(text)} /> : null}
      </div>
      {text
        ? <PrettyPre className='max-h-64 overflow-auto rounded-md bg-muted p-3 text-xs break-words whitespace-pre-wrap' text={text} />
        : <div className='rounded-md bg-muted/50 p-3 text-xs text-muted-foreground'>{empty}</div>}
    </div>
  )
}

export function MessageCard({ role, content }: { role: string; content: string }) {
  return (
    <div className='space-y-2 rounded-md bg-muted p-3'>
      <Badge variant='outline' className={`font-mono ${ROLE_STYLE[role] ?? ''}`}>{role}</Badge>
      <PrettyPre text={content} />
    </div>
  )
}
