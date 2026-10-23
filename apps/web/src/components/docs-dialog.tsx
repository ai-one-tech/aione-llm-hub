import { useEffect, useState } from 'react'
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

export const OPEN_DOCS_EVENT = 'aione:open-docs'

type Endpoint = {
  method: 'GET' | 'POST'
  path: string
  desc: string
}

// 调用入口（虚拟密钥鉴权），按协议分组
const OPENAI_ENDPOINTS: Endpoint[] = [
  { method: 'POST', path: '/v1/chat/completions', desc: '对话调用：model 填 sceneCode，兼容 OpenAI 格式' },
  { method: 'POST', path: '/v1/responses', desc: '对话调用（OpenAI 新版 Responses 协议）：model 填 sceneCode，input 传文本或消息数组' },
  { method: 'GET', path: '/v1/models', desc: '当前虚拟密钥可调用的 sceneCode 列表' },
]

const ANTHROPIC_ENDPOINTS: Endpoint[] = [
  { method: 'POST', path: '/v1/messages', desc: '对话调用（Anthropic Messages 协议）：model 填 sceneCode，system / messages 兼容 Anthropic 格式' },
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

  // 其他页面（如总览的「网关入口」节点）可通过该事件打开文档弹窗
  useEffect(() => {
    const onOpen = () => setOpen(true)
    window.addEventListener(OPEN_DOCS_EVENT, onOpen)
    return () => window.removeEventListener(OPEN_DOCS_EVENT, onOpen)
  }, [])

  const curlOpenAI = `curl -X POST '${origin}/v1/chat/completions' \\
  -H 'Authorization: Bearer <API_KEY>' \\
  -H 'Content-Type: application/json' \\
  -d '{
    "model": "<sceneCode>",
    "messages": [{"role": "user", "content": "{\\"key\\": \\"value\\"}"}]
  }'`

  const curlResponses = `curl -X POST '${origin}/v1/responses' \\
  -H 'Authorization: Bearer <API_KEY>' \\
  -H 'Content-Type: application/json' \\
  -d '{
    "model": "<sceneCode>",
    "input": [{"role": "user", "content": "{\\"key\\": \\"value\\"}"}]
  }'`

  const curlAnthropic = `curl -X POST '${origin}/v1/messages' \\
  -H 'x-api-key: <API_KEY>' \\
  -H 'anthropic-version: 2023-06-01' \\
  -H 'Content-Type: application/json' \\
  -d '{
    "model": "<sceneCode>",
    "max_tokens": 1024,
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
        <DialogContent className='sm:max-w-4xl'>
          <DialogHeader>
            <DialogTitle>使用说明</DialogTitle>
            <DialogDescription>
              通过虚拟密钥调用场景。以下端点域名取自当前访问地址。
            </DialogDescription>
          </DialogHeader>
          <div className='max-h-[65vh] overflow-y-auto pe-3'>
            <Tabs defaultValue='openai' className='space-y-4'>
              <TabsList>
                <TabsTrigger value='openai'>OpenAI 协议</TabsTrigger>
                <TabsTrigger value='anthropic'>Anthropic 协议</TabsTrigger>
              </TabsList>

              <TabsContent value='openai' className='space-y-5'>
                <Section title='1. 鉴权'>
                  <p className='text-sm text-muted-foreground'>
                    在「<Link to='/api-keys' className='text-primary underline underline-offset-4' onClick={() => setOpen(false)}>虚拟密钥</Link>」页面创建密钥，调用时放入请求头：
                  </p>
                  <CodeBlock code='Authorization: Bearer <API_KEY>' />
                </Section>

                <Section title='2. 调用端点'>
                  <div className='space-y-2'>
                    {OPENAI_ENDPOINTS.map((e) => (
                      <EndpointRow key={e.path} origin={origin} e={e} />
                    ))}
                  </div>
                  <p className='text-xs text-muted-foreground'>
                    设置 stream=true 时以 SSE 流式返回；traceId 见响应头 X-Trace-Id。
                    对话端点与 Anthropic 端点共用同一套鉴权、场景渲染与重试/降级逻辑，仅请求/响应格式不同。
                  </p>
                </Section>

                <Section title='3. Chat Completions 调用示例'>
                  <p className='text-sm text-muted-foreground'>
                    model 填 sceneCode；取最后一条 user 消息的 JSON 对象作为变量，其余消息及 temperature 等参数会被忽略。
                  </p>
                  <CodeBlock code={curlOpenAI} />
                  <p className='text-xs text-muted-foreground'>
                    OpenAI SDK 的 base_url 设为 <code>{origin}/v1</code> 即可。
                  </p>
                </Section>

                <Section title='4. Responses 协议（OpenAI 新版）'>
                  <p className='text-sm text-muted-foreground'>
                    兼容 OpenAI Responses API：<code>input</code> 可为文本或消息数组（content 为文本、input_text 片段数组或 JSON 对象）。
                    取最后一条 user 消息的 JSON 对象作为模板变量；若为非 JSON 文本，则不渲染模板，<code>input</code> 与 <code>instructions</code> 原样传给上游。
                  </p>
                  <CodeBlock code={curlResponses} />
                  <ul className='list-disc space-y-1 ps-5 text-xs text-muted-foreground'>
                    <li>
                      <code>input</code> / <code>instructions</code> / <code>stream</code> 之外的参数（如 temperature）会被忽略。
                    </li>
                    <li>
                      非流式返回 <code>response</code> 对象；<code>stream=true</code> 时返回 <code>response.*</code> SSE 事件。
                    </li>
                    <li>
                      可选 <code>biz_id</code>（或请求头 X-Biz-Id）关联业务 ID，<code>debug=true</code> 时附带发给上游的请求参数。
                    </li>
                    <li>
                      OpenAI SDK 调用：<code>client.responses.create(model=&lt;sceneCode&gt;, input=...)</code>，base_url 同为 <code>{origin}/v1</code>。
                    </li>
                  </ul>
                </Section>
              </TabsContent>

              <TabsContent value='anthropic' className='space-y-5'>
                <Section title='1. 鉴权'>
                  <p className='text-sm text-muted-foreground'>
                    在「<Link to='/api-keys' className='text-primary underline underline-offset-4' onClick={() => setOpen(false)}>虚拟密钥</Link>」页面创建密钥，调用时放入请求头（官方 SDK 默认）：
                  </p>
                  <CodeBlock code='x-api-key: <API_KEY>' />
                  <p className='text-xs text-muted-foreground'>
                    也支持 <code>Authorization: Bearer &lt;API_KEY&gt;</code>。
                  </p>
                </Section>

                <Section title='2. 调用端点'>
                  <div className='space-y-2'>
                    {ANTHROPIC_ENDPOINTS.map((e) => (
                      <EndpointRow key={e.path} origin={origin} e={e} />
                    ))}
                  </div>
                  <p className='text-xs text-muted-foreground'>
                    设置 stream=true 时以 SSE 流式返回；traceId 见响应头 X-Trace-Id。
                  </p>
                </Section>

                <Section title='3. Messages 调用示例'>
                  <p className='text-sm text-muted-foreground'>
                    兼容 Anthropic Messages API：<code>messages</code> 的 content 可为文本、text 块数组或 JSON 对象；顶层 <code>system</code> 可为文本或 text 块数组。
                    取最后一条 user 消息的 JSON 对象作为模板变量；若为非 JSON 文本，则不渲染模板，<code>system</code> 与 <code>messages</code> 原样传给上游。
                  </p>
                  <CodeBlock code={curlAnthropic} />
                  <ul className='list-disc space-y-1 ps-5 text-xs text-muted-foreground'>
                    <li>
                      <code>model</code> / <code>system</code> / <code>messages</code> / <code>stream</code> 之外的参数（如 max_tokens、temperature）会被忽略，图片、tool 等非文本块同样忽略。
                    </li>
                    <li>
                      非流式返回 <code>message</code> 对象；<code>stream=true</code> 时返回 <code>message_start</code>、<code>content_block_delta</code>、<code>message_stop</code> 等 SSE 事件。
                    </li>
                    <li>
                      可选 <code>biz_id</code>（或请求头 X-Biz-Id）关联业务 ID，<code>debug=true</code> 时附带发给上游的请求参数；错误为 Anthropic 格式（<code>{'{"type":"error","error":{...}}'}</code>）。
                    </li>
                    <li>
                      Anthropic SDK 调用：<code>base_url</code> 设为 <code>{origin}</code>（不带 /v1，SDK 会自动拼接 /v1/messages），<code>client.messages.create(model=&lt;sceneCode&gt;, ...)</code>；Claude Code 设置 <code>ANTHROPIC_BASE_URL={origin}</code> 即可。
                    </li>
                  </ul>
                </Section>
              </TabsContent>
            </Tabs>

            <div className='mt-5'>
              <Section title='其他'>
                <div className='space-y-2'>
                  {EXTRA.map((e) => (
                    <EndpointRow key={e.path} origin={origin} e={e} />
                  ))}
                </div>
              </Section>
            </div>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}
