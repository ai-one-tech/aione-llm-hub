import { useState } from 'react'
import { BookOpen, Copy } from 'lucide-react'
import { Link } from '@tanstack/react-router'
import { toast } from 'sonner'
import { copyText } from '@/lib/clipboard'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { ScrollArea } from '@/components/ui/scroll-area'

type Endpoint = {
  method: 'GET' | 'POST'
  path: string
  desc: string
}

// 调用入口（API Key 鉴权）
const ENDPOINTS: Endpoint[] = [
  { method: 'POST', path: '/v1/chat/completions', desc: '对话调用：model 填 sceneCode，兼容 OpenAI 格式' },
  { method: 'GET', path: '/v1/models', desc: '当前 API Key 可调用的 sceneCode 列表' },
]

const EXTRA: Endpoint[] = [
  { method: 'GET', path: '/swagger/index.html', desc: 'Swagger 接口文档（仅在服务端开启时可用）' },
  { method: 'GET', path: '/healthz', desc: '健康检查' },
]

function CodeBlock({ code }: { code: string }) {
  const onCopy = async () => {
    if (await copyText(code)) toast.success('已复制')
    else toast.error('复制失败')
  }
  return (
    <div className='relative'>
      <pre className='overflow-x-auto rounded-md bg-muted p-3 pe-10 text-xs leading-relaxed'>
        <code>{code}</code>
      </pre>
      <Button
        type='button'
        variant='ghost'
        size='icon'
        className='absolute end-1 top-1 size-7'
        onClick={onCopy}
      >
        <Copy size={14} />
        <span className='sr-only'>复制</span>
      </Button>
    </div>
  )
}

function EndpointRow({ origin, e }: { origin: string; e: Endpoint }) {
  const url = origin + e.path
  return (
    <div className='flex items-start gap-3 rounded-md border p-3'>
      <span className='mt-0.5 w-12 shrink-0 rounded bg-primary/10 px-1.5 py-0.5 text-center text-xs font-semibold text-primary'>
        {e.method}
      </span>
      <div className='min-w-0 flex-1'>
        <code className='break-all text-sm'>{url}</code>
        <p className='mt-1 text-xs text-muted-foreground'>{e.desc}</p>
      </div>
      <Button
        type='button'
        variant='ghost'
        size='icon'
        className='size-7 shrink-0'
        onClick={async () => {
          if (await copyText(url)) toast.success('已复制')
          else toast.error('复制失败')
        }}
      >
        <Copy size={14} />
        <span className='sr-only'>复制地址</span>
      </Button>
    </div>
  )
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className='space-y-2'>
      <h3 className='text-sm font-semibold'>{title}</h3>
      {children}
    </section>
  )
}

/** 顶栏「文档」入口：弹窗展示使用说明与各调用端点（域名取当前访问地址）。 */
export function DocsDialog() {
  const [open, setOpen] = useState(false)
  const origin = window.location.origin

  const curlOpenAI = `curl -X POST '${origin}/v1/chat/completions' \\
  -H 'Authorization: Bearer <API_KEY>' \\
  -H 'Content-Type: application/json' \\
  -d '{
    "model": "<sceneCode>",
    "messages": [{"role": "user", "content": "{\\"key\\": \\"value\\"}"}]
  }'`

  return (
    <>
      <Button
        variant='ghost'
        size='icon'
        className='scale-95 rounded-full'
        onClick={() => setOpen(true)}
      >
        <BookOpen className='size-[1.2rem]' />
        <span className='sr-only'>使用文档</span>
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className='sm:max-w-2xl'>
          <DialogHeader>
            <DialogTitle>使用说明</DialogTitle>
            <DialogDescription>
              通过 API Key 调用 Scene 场景。以下端点域名取自当前访问地址。
            </DialogDescription>
          </DialogHeader>
          <ScrollArea className='max-h-[65vh] pe-3'>
            <div className='space-y-5'>
              <Section title='1. 鉴权'>
                <p className='text-sm text-muted-foreground'>
                  在「<Link to='/api-keys' className='text-primary underline underline-offset-4' onClick={() => setOpen(false)}>API Key</Link>」页面创建密钥，调用时放入请求头：
                </p>
                <CodeBlock code='Authorization: Bearer <API_KEY>' />
              </Section>

              <Section title='2. 调用端点'>
                <div className='space-y-2'>
                  {ENDPOINTS.map((e) => (
                    <EndpointRow key={e.path} origin={origin} e={e} />
                  ))}
                </div>
                <p className='text-xs text-muted-foreground'>
                  设置 stream=true 时以 SSE 流式返回；traceId 见响应头 X-Trace-Id。
                </p>
              </Section>

              <Section title='3. 调用示例'>
                <p className='text-sm text-muted-foreground'>
                  model 填 sceneCode；取最后一条 user 消息的 JSON 对象作为变量，其余消息及 temperature 等参数会被忽略。
                </p>
                <CodeBlock code={curlOpenAI} />
                <p className='text-xs text-muted-foreground'>
                  OpenAI SDK 的 base_url 设为 <code>{origin}/v1</code> 即可。
                </p>
              </Section>

              <Section title='4. 其他'>
                <div className='space-y-2'>
                  {EXTRA.map((e) => (
                    <EndpointRow key={e.path} origin={origin} e={e} />
                  ))}
                </div>
              </Section>
            </div>
          </ScrollArea>
        </DialogContent>
      </Dialog>
    </>
  )
}
