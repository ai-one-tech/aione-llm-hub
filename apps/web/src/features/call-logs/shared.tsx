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
        {text ? <CopyButton text={text} /> : null}
      </div>
      {text
        ? <pre className='max-h-64 overflow-auto rounded-md bg-muted p-3 text-xs break-words whitespace-pre-wrap'>{text}</pre>
        : <div className='rounded-md bg-muted/50 p-3 text-xs text-muted-foreground'>{empty}</div>}
    </div>
  )
}

export function MessageCard({ role, content }: { role: string; content: string }) {
  return (
    <div className='space-y-2 rounded-md bg-muted p-3'>
      <Badge variant='outline' className={`font-mono ${ROLE_STYLE[role] ?? ''}`}>{role}</Badge>
      <pre className='text-xs break-words whitespace-pre-wrap'>{content}</pre>
    </div>
  )
}
