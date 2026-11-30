import { useRef, useState } from 'react'
import { FileAudio, FileText, Image as ImageIcon, Paperclip, Video, X } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { type Attachment, type AttachmentRef, MAX_FILE_BYTES, MAX_TOTAL_BYTES, readAttachment } from './chat'

const fmtSize = (n: number) => (n >= 1048576 ? `${(n / 1048576).toFixed(1)} MB` : `${Math.max(1, Math.round(n / 1024))} KB`)

function KindIcon({ mime }: { mime: string }) {
  const k = mime.split('/')[0]
  const C = k === 'image' ? ImageIcon : k === 'audio' ? FileAudio : k === 'video' ? Video : FileText
  return <C className='size-4 shrink-0 text-muted-foreground' />
}

/** 图片大图查看。 */
function ImageViewer({ src, name, onClose }: { src: string | null; name: string; onClose: () => void }) {
  const [failed, setFailed] = useState(false)
  return (
    <Dialog open={!!src} onOpenChange={(o) => { if (!o) { setFailed(false); onClose() } }}>
      <DialogContent className='max-w-4xl'>
        <DialogHeader><DialogTitle className='truncate'>{name}</DialogTitle></DialogHeader>
        {src && (failed
          ? <p className='py-8 text-center text-sm text-muted-foreground'>图片无法显示（base64 数据损坏或浏览器不支持该格式）</p>
          : <img src={src} alt={name} className='mx-auto max-h-[75vh] max-w-full rounded object-contain' onError={() => setFailed(true)} />)}
      </DialogContent>
    </Dialog>
  )
}

/** 多媒体附件上传：图片 / 音频 / 视频 / 文件；每个附件可填写原始地址（x_source_url）。 */
export function AttachmentPicker({ value, onChange, disabled }: { value: Attachment[]; onChange: (v: Attachment[]) => void; disabled?: boolean }) {
  const ref = useRef<HTMLInputElement>(null)
  const [viewing, setViewing] = useState<Attachment | null>(null)

  const pick = async (files: FileList | null) => {
    if (!files?.length) return
    let total = value.reduce((s, a) => s + a.size, 0)
    const added: Attachment[] = []
    for (const f of Array.from(files)) {
      if (f.size > MAX_FILE_BYTES) { toast.error(`${f.name} 超过单文件上限 ${fmtSize(MAX_FILE_BYTES)}`); continue }
      if (total + f.size > MAX_TOTAL_BYTES) { toast.error(`附件总大小不能超过 ${fmtSize(MAX_TOTAL_BYTES)}`); break }
      try {
        added.push(await readAttachment(f))
        total += f.size
      } catch (e) {
        toast.error(e instanceof Error ? e.message : '读取文件失败')
      }
    }
    if (added.length) onChange([...value, ...added])
    if (ref.current) ref.current.value = '' // 允许再次选择同一文件
  }

  const patch = (id: string, sourceUrl: string) => onChange(value.map((a) => (a.id === id ? { ...a, sourceUrl } : a)))

  return (
    <div className='space-y-2'>
      <div className='flex items-center gap-3'>
        <input ref={ref} type='file' multiple className='hidden' onChange={(e) => void pick(e.target.files)} />
        <Button type='button' variant='outline' size='sm' disabled={disabled} onClick={() => ref.current?.click()}>
          <Paperclip className='size-4' />添加文件
        </Button>
        <span className='text-xs text-muted-foreground'>图片、音频（mp3 / wav）、视频、PDF 等，随最后一条 user 消息发送；原始地址对应 x_source_url，转发上游前剥离，日志只保留该地址</span>
      </div>
      {value.map((a) => (
        <div key={a.id} className='flex items-center gap-2 rounded-md border p-2'>
          {a.mime.startsWith('image/') ? (
            <button type='button' className='shrink-0 overflow-hidden rounded border' title='查看大图' onClick={() => setViewing(a)}>
              <img src={a.dataUrl} alt={a.name} className='size-9 object-cover' />
            </button>
          ) : <KindIcon mime={a.mime} />}
          <div className='w-44 shrink-0 truncate text-sm' title={a.name}>{a.name}</div>
          <span className='w-32 shrink-0 truncate text-xs text-muted-foreground' title={a.mime}>{a.mime} · {fmtSize(a.size)}</span>
          <Input className='h-8 flex-1 text-xs' value={a.sourceUrl} placeholder='原始地址 x_source_url（可选，https://…）' onChange={(e) => patch(a.id, e.target.value)} />
          <Button type='button' variant='ghost' size='icon' className='size-8 shrink-0' title='移除' onClick={() => onChange(value.filter((x) => x.id !== a.id))}>
            <X className='size-4' />
          </Button>
        </div>
      ))}
      <ImageViewer src={viewing?.dataUrl ?? null} name={viewing?.name ?? ''} onClose={() => setViewing(null)} />
    </div>
  )
}

/** 调用记录里的附件摘要（不含内容）。图片用发给上游的 base64（previews，与 items 按序对应）显示，不依赖来源地址；没有预览时只显示文件名。 */
export function AttachmentChips({ items, previews }: { items: AttachmentRef[]; previews?: string[] }) {
  const [view, setView] = useState<{ src: string; name: string } | null>(null)
  if (!items.length) return null
  return (
    <div className='flex flex-wrap gap-2 text-xs text-muted-foreground'>
      {items.map((a, i) => {
        const src = previews?.[i] ?? ''
        const viewable = a.mime.startsWith('image/') && !!src
        return (
          <span key={i} className='inline-flex max-w-full items-center gap-1 rounded border px-2 py-0.5'>
            {viewable ? (
              <button type='button' className='inline-flex items-center gap-1 hover:text-foreground' title='查看图片' onClick={() => setView({ src, name: a.name })}>
                <img src={src} alt='' className='size-5 rounded object-cover' />
                <span className='truncate'>{a.name}</span>
              </button>
            ) : (
              <>
                <KindIcon mime={a.mime} />
                <span className='truncate' title={a.name}>{a.name}</span>
              </>
            )}
            <span>· {fmtSize(a.size)}</span>
            {a.source && <a href={a.source} target='_blank' rel='noreferrer' className='truncate text-primary underline-offset-2 hover:underline' title={a.source}>来源</a>}
          </span>
        )
      })}
      <ImageViewer src={view?.src ?? null} name={view?.name ?? ''} onClose={() => setView(null)} />
    </div>
  )
}
