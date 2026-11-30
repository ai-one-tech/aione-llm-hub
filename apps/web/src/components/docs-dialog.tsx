import { useEffect, useState } from 'react'
import { BookOpen, Check, Copy, FileText, Link as LinkIcon } from 'lucide-react'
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
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

export const OPEN_DOCS_EVENT = 'aione:open-docs'

// 公开（无需登录）的 Markdown 使用说明，便于分享给其他 AI Agent 读取
const DOC_PATH = '/docs/usage.md'

type Endpoint = {
  method: 'GET' | 'POST'
  path: string
  desc: string
}

// 调用入口（虚拟密钥鉴权），按协议分组
const OPENAI_ENDPOINTS: Endpoint[] = [
  { method: 'POST', path: '/v1/chat/completions', desc: '对话调用：model 填 sceneCode，兼容 OpenAI 格式' },
  { method: 'POST', path: '/v1/responses', desc: '对话调用（OpenAI 新版 Responses 协议）：model 填 sceneCode，input 传文本或消息数组' },
  { method: 'POST', path: '/v1/embeddings', desc: '向量嵌入（OpenAI Embeddings 协议）：model 填嵌入场景的 sceneCode，请求体原样透传' },
  { method: 'GET', path: '/v1/models', desc: '当前虚拟密钥可调用的 sceneCode 列表，task_type 区分 chat 推理 / embedding 嵌入' },
]

const ANTHROPIC_ENDPOINTS: Endpoint[] = [
  { method: 'POST', path: '/v1/messages', desc: '对话调用（Anthropic Messages 协议）：model 填 sceneCode，system / messages 兼容 Anthropic 格式' },
]

const EXTRA: Endpoint[] = [
  { method: 'GET', path: '/swagger/index.html', desc: 'Swagger 接口文档（仅在服务端开启时可用）' },
  { method: 'GET', path: '/healthz', desc: '健康检查' },
]

const TEMPLATE_EXAMPLE = `[
  {"role": "system", "content": "你是一名翻译，目标语言：{{lang}}。"},
  {"role": "user", "content": "请翻译：{{text}}"}
]`

const VARS_EXAMPLE = '{"lang": "英文", "text": "你好，世界"}'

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

function BaseUrlRow({ label, url, hint }: { label: string; url: string; hint?: string }) {
  return (
    <div className='flex items-start gap-3 rounded-md border p-3'>
      <span className='mt-0.5 shrink-0 rounded bg-primary/10 px-1.5 py-0.5 text-center text-xs font-semibold text-primary'>
        {label}
      </span>
      <div className='min-w-0 flex-1'>
        <code className='break-all text-sm'>{url}</code>
        {hint && <p className='mt-1 text-xs text-muted-foreground'>{hint}</p>}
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
        <span className='sr-only'>复制 base_url</span>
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

/** 弹窗右上角「拷贝」：二级菜单选择拷贝 Markdown 正文或无需登录即可访问的文档链接。 */
function CopyMenu() {
  const [done, setDone] = useState(false)
  const flash = () => {
    setDone(true)
    setTimeout(() => setDone(false), 1500)
  }
  const copyMarkdown = async () => {
    try {
      const res = await fetch(DOC_PATH, { cache: 'no-cache' })
      if (!res.ok) throw new Error(String(res.status))
      if (!(await copyText(await res.text()))) throw new Error('copy')
      toast.success('已复制 Markdown')
      flash()
    } catch {
      toast.error('复制失败')
    }
  }
  const copyUrl = async () => {
    if (await copyText(window.location.origin + DOC_PATH)) {
      toast.success('已复制链接（无需登录即可访问）')
      flash()
    } else toast.error('复制失败')
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          type='button'
          variant='ghost'
          size='sm'
          className='absolute inset-e-12 top-3 h-8 gap-1.5 px-2 text-muted-foreground'
        >
          {done ? <Check size={14} /> : <Copy size={14} />}
          拷贝
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align='end'>
        <DropdownMenuItem onSelect={copyMarkdown}>
          <FileText size={14} />
          拷贝 Markdown
        </DropdownMenuItem>
        <DropdownMenuItem onSelect={copyUrl}>
          <LinkIcon size={14} />
          拷贝链接（免登录，供 AI Agent 读取）
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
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

  const curlMedia = `curl -X POST '${origin}/v1/chat/completions' \\
  -H 'Authorization: Bearer <API_KEY>' \\
  -H 'Content-Type: application/json' \\
  -d '{
    "model": "<sceneCode>",
    "messages": [{"role": "user", "content": [
      {"type": "text", "text": "{\\"page_no\\": 3}"},
      {"type": "image_url",
       "image_url": {"url": "data:image/jpeg;base64,..."},
       "x_source_url": "https://oss.example.com/p3.jpg"},
      {"type": "input_audio",
       "input_audio": {"data": "<base64>", "format": "mp3"},
       "x_source_url": "https://oss.example.com/a.mp3"},
      {"type": "video_url",
       "video_url": {"url": "https://oss.example.com/v.mp4"}},
      {"type": "file",
       "file": {"filename": "doc.pdf", "file_data": "data:application/pdf;base64,..."},
       "x_source_url": "https://oss.example.com/doc.pdf"}
    ]}]
  }'`

  const curlEmbeddings = `curl -X POST '${origin}/v1/embeddings' \\
  -H 'Authorization: Bearer <API_KEY>' \\
  -H 'Content-Type: application/json' \\
  -d '{
    "model": "<sceneCode>",
    "input": ["第一段文本", "第二段文本"]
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


  const templateGuide = (
    <Section title='场景与提示词模板（推理场景）'>
      <div className='space-y-3 text-sm text-muted-foreground'>
        <p>
          <b className='text-foreground'>场景</b>把「提示词模板 + 模型 + 调用参数」封装在一起，调用时 <code>model</code> 填场景的 sceneCode；
          每次修改生成不可变版本，激活后的版本对外生效，可随时回退。以下模板与变量仅适用于推理场景，嵌入场景见「Embeddings」一节。
        </p>
        <p>
          <b className='text-foreground'>模板</b>是一组消息（role 为 system / user / assistant），在 content 中用 <code>{'{{变量名}}'}</code> 引用变量，
          支持点路径引用嵌套对象，如 <code>{'{{user.name}}'}</code>；模板用到的变量必须在变量定义中声明。
        </p>
        <CodeBlock code={TEMPLATE_EXAMPLE} />
        <p>
          <b className='text-foreground'>变量定义</b>包含 <code>name</code>、<code>required</code>（必填）、<code>default</code>（默认值）、<code>description</code>（说明）。
        </p>
        <p>
          <b className='text-foreground'>调用时传变量</b>：把一个 JSON 对象放进<b className='text-foreground'>最后一条 user 消息</b>的 content，键为变量名：
        </p>
        <CodeBlock code={VARS_EXAMPLE} />
        <ul className='list-disc space-y-1 ps-5 text-xs'>
          <li>未传的变量使用默认值；既未传又无默认值时，必填变量报错「缺少必填变量」，非必填按空字符串替换。</li>
          <li>对象、数组、数字等非字符串值会序列化为 JSON 文本后替换。</li>
          <li>若最后一条 user 消息不是 JSON 对象（普通文本），则不渲染模板，消息原样传给上游模型。</li>
          <li>建议：稳定的指令放 system，变化的内容抽成变量放 user；为变量写清 description、为可省略的变量设置 default；在 Playground 调试通过后再激活版本。</li>
          <li>AI Agent 调用步骤：获取 API_KEY 与 sceneCode（可 GET /v1/models）→ 按变量定义构造 JSON 对象 → 序列化后作为最后一条 user 消息 → 按协议发起请求。</li>
        </ul>
        <p className='text-xs'>
          完整说明（Markdown，免登录）：<code className='break-all'>{origin}{DOC_PATH}</code>
        </p>
      </div>
    </Section>
  )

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
          <CopyMenu />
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
                <Section title='1. 基础端点（base_url）'>
                  <BaseUrlRow label='OpenAI' url={`${origin}/v1`} hint='OpenAI SDK 的 base_url；model 填 sceneCode' />
                </Section>

                <Section title='2. 鉴权'>
                  <p className='text-sm text-muted-foreground'>
                    在「<Link to='/api-keys' className='text-primary underline underline-offset-4' onClick={() => setOpen(false)}>虚拟密钥</Link>」页面创建密钥，调用时放入请求头：
                  </p>
                  <CodeBlock code='Authorization: Bearer <API_KEY>' />
                </Section>

                <Section title='3. 调用端点'>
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

                <Section title='4. Chat Completions 调用示例'>
                  <p className='text-sm text-muted-foreground'>
                    model 填 sceneCode；取最后一条 user 消息的 JSON 对象作为变量，tools、tool_choice、temperature、enable_thinking 等其余参数原样透传给上游，与场景调用参数同名的以场景配置为准。
                  </p>
                  <CodeBlock code={curlOpenAI} />
                  <p className='text-xs text-muted-foreground'>
                    OpenAI SDK 的 base_url 设为 <code>{origin}/v1</code> 即可。
                  </p>
                </Section>

                <Section title='5. Responses 协议（OpenAI 新版）'>
                  <p className='text-sm text-muted-foreground'>
                    兼容 OpenAI Responses API：<code>input</code> 可为文本或消息数组（content 为文本、input_text 片段数组或 JSON 对象）。
                    取最后一条 user 消息的 JSON 对象作为模板变量；若为非 JSON 文本，则不渲染模板，<code>input</code> 与 <code>instructions</code> 原样传给上游。
                  </p>
                  <CodeBlock code={curlResponses} />
                  <ul className='list-disc space-y-1 ps-5 text-xs text-muted-foreground'>
                    <li>
                      除 <code>input</code> / <code>instructions</code> / <code>stream</code> 外，tools、tool_choice、temperature 等其余参数转换后透传给上游（<code>max_output_tokens</code> 转为 max_tokens，<code>reasoning.effort</code> 转为 reasoning_effort），与场景调用参数同名的以场景配置为准。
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

                <Section title='6. Embeddings（嵌入场景）'>
                  <p className='text-sm text-muted-foreground'>
                    场景分<b className='text-foreground'>推理</b>与<b className='text-foreground'>嵌入</b>两种类型（创建后不可修改）。嵌入场景没有提示词模板与变量，只配置主模型、降级模型、超时与重试；
                    调用 <code>/v1/embeddings</code> 时请求体原样透传给上游，仅把 <code>model</code> 换成上游真实模型名，响应原样返回。
                  </p>
                  <CodeBlock code={curlEmbeddings} />
                  <ul className='list-disc space-y-1 ps-5 text-xs text-muted-foreground'>
                    <li>
                      <code>model</code> 填<b>嵌入场景</b>的 sceneCode；<code>input</code> 可为字符串、字符串数组或 token 数组，<code>dimensions</code>、<code>encoding_format</code> 等其余字段原样透传。
                    </li>
                    <li>
                      推理场景只能调用对话端点，嵌入场景只能调用本端点，类型用错返回 400；<code>GET /v1/models</code> 的 <code>task_type</code> 可区分（<code>chat</code> / <code>embedding</code>）。
                    </li>
                    <li>
                      主模型失败时按版本配置重试 / 降级；traceId 见响应头 X-Trace-Id，每次调用都会写入调用日志。仅支持 OpenAI 兼容类型的供应商，不支持 stream。
                    </li>
                    <li>
                      OpenAI SDK 调用：<code>client.embeddings.create(model=&lt;sceneCode&gt;, input=...)</code>，base_url 同为 <code>{origin}/v1</code>。
                    </li>
                  </ul>
                </Section>
                <Section title='7. 多模态输入（图片 / 音频 / 视频 / 文件）与 x_source_url'>
                  <p className='text-sm text-muted-foreground'>
                    最后一条 user 消息的 <code>content</code> 用数组：<code>text</code> 片段放变量 JSON，其余片段放媒体。网关渲染模板后，把媒体片段挂到最后一条 user 消息上再发给上游；
                    场景绑定的模型须支持对应输入。
                  </p>
                  <CodeBlock code={curlMedia} />
                  <ul className='list-disc space-y-1 ps-5 text-xs text-muted-foreground'>
                    <li>
                      片段类型：<code>image_url</code>（URL 或 base64 data URL）、<code>input_audio</code>（<code>data</code> 为纯 base64，<code>format</code> 为 wav / mp3）、
                      <code>video_url</code>（OpenAI 官方不支持，仅部分兼容上游支持）、<code>file</code>（<code>file_data</code> 为 data URL，或 <code>file_id</code>）。
                      Responses 协议对应 <code>input_image</code> / <code>input_file</code>，Anthropic 协议对应 <code>image</code> / <code>document</code> 块，同样支持 <code>x_source_url</code>。
                    </li>
                    <li>
                      <code>x_source_url</code>（可选）：媒体的原始 http(s) 地址。可与片段类型字段同级，也可放在 <code>image_url</code> / <code>file</code> 等内层对象里。
                      转发上游前会被剥离，不会到达上游；调用日志只保存这个地址，不保存 base64，评测回放时可据此重新下载。
                    </li>
                    <li>
                      不传 <code>x_source_url</code> 时：若片段本身是 http(s) 地址则记录它；传的是 base64 则日志里没有来源，只留类型、mime 与长度。
                    </li>
                    <li>
                      日志的原始请求（debug / GLOBAL_DEBUG）中，base64 内容一律替换为占位；请求体上限由 <code>MAX_REQUEST_BODY_BYTES</code> 控制（默认 64 MiB）。
                    </li>
                    <li>
                      Anthropic 类型上游：<code>file</code> 转为 document 块（PDF 等），<code>file_id</code>、音频、视频不支持，会返回错误而非静默丢弃。
                    </li>
                  </ul>
                </Section>
              </TabsContent>

              <TabsContent value='anthropic' className='space-y-5'>
                <Section title='1. 基础端点（base_url）'>
                  <BaseUrlRow label='Anthropic' url={origin} hint='Anthropic SDK 的 base_url（不带 /v1，SDK 会自动拼接 /v1/messages）；Claude Code 设置 ANTHROPIC_BASE_URL' />
                </Section>

                <Section title='2. 鉴权'>
                  <p className='text-sm text-muted-foreground'>
                    在「<Link to='/api-keys' className='text-primary underline underline-offset-4' onClick={() => setOpen(false)}>虚拟密钥</Link>」页面创建密钥，调用时放入请求头（官方 SDK 默认）：
                  </p>
                  <CodeBlock code='x-api-key: <API_KEY>' />
                  <p className='text-xs text-muted-foreground'>
                    也支持 <code>Authorization: Bearer &lt;API_KEY&gt;</code>。
                  </p>
                </Section>

                <Section title='3. 调用端点'>
                  <div className='space-y-2'>
                    {ANTHROPIC_ENDPOINTS.map((e) => (
                      <EndpointRow key={e.path} origin={origin} e={e} />
                    ))}
                  </div>
                  <p className='text-xs text-muted-foreground'>
                    设置 stream=true 时以 SSE 流式返回；traceId 见响应头 X-Trace-Id。
                  </p>
                </Section>

                <Section title='4. Messages 调用示例'>
                  <p className='text-sm text-muted-foreground'>
                    兼容 Anthropic Messages API：<code>messages</code> 的 content 可为文本、text 块数组或 JSON 对象；顶层 <code>system</code> 可为文本或 text 块数组。
                    取最后一条 user 消息的 JSON 对象作为模板变量；若为非 JSON 文本，则不渲染模板，<code>system</code> 与 <code>messages</code> 原样传给上游。
                  </p>
                  <CodeBlock code={curlAnthropic} />
                  <ul className='list-disc space-y-1 ps-5 text-xs text-muted-foreground'>
                    <li>
                      <code>model</code> / <code>system</code> / <code>messages</code> / <code>stream</code> 之外的参数（如 max_tokens、temperature）转换后透传给上游，与场景调用参数同名的以场景配置为准；图片、tool 等非文本块仍会被忽略。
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

            <div className='mt-5 space-y-5'>
              {templateGuide}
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
