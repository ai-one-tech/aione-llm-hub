import { useRef, useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Loader2, Upload } from 'lucide-react'
import { toast } from 'sonner'
import { providerApi } from '@/api/client'
import type { Provider } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Textarea } from '@/components/ui/textarea'

export function ExportDialog({ providers, onClose }: { providers: Provider[]; onClose: () => void }) {
  const [ids, setIds] = useState<number[]>(() => providers.map((p) => p.id))
  const allChecked = providers.length > 0 && ids.length === providers.length

  const exporting = useMutation({
    mutationFn: () => providerApi.exportProviders(ids),
    onSuccess: (data) => {
      const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `providers-${new Date().toISOString().slice(0, 10)}.json`
      a.click()
      URL.revokeObjectURL(url)
      toast.success(`已导出 ${data.providers.length} 个供应商`)
      onClose()
    },
  })

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle>导出供应商</DialogTitle>
          <DialogDescription>导出所选供应商的全部配置与模型启停状态（含明文凭证，请妥善保管）。</DialogDescription>
        </DialogHeader>
        <div className='max-h-72 space-y-1 overflow-y-auto'>
          <label className='flex items-center gap-2 rounded-md px-2 py-1.5 text-sm font-medium hover:bg-accent'>
            <Checkbox checked={allChecked} onCheckedChange={(v) => setIds(v ? providers.map((p) => p.id) : [])} />
            全选（{ids.length} / {providers.length}）
          </label>
          {providers.map((p) => (
            <label key={p.id} className='flex items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-accent'>
              <Checkbox
                checked={ids.includes(p.id)}
                onCheckedChange={(v) => setIds((cur) => (v ? [...cur, p.id] : cur.filter((i) => i !== p.id)))}
              />
              <span className='truncate'>{p.name}</span>
            </label>
          ))}
        </div>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button disabled={ids.length === 0 || exporting.isPending} onClick={() => exporting.mutate()}>导出</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function ImportDialog({ onClose, onImported }: { onClose: () => void; onImported: () => void }) {
  const [text, setText] = useState('')
  const [fileName, setFileName] = useState('')
  const fileRef = useRef<HTMLInputElement>(null)

  const readFile = async (f: File) => {
    try {
      setText(await f.text())
      setFileName(f.name)
    } catch {
      toast.error('文件读取失败')
    }
  }

  const importing = useMutation({
    mutationFn: () => {
      let data: unknown
      try {
        data = JSON.parse(text)
      } catch {
        return Promise.reject(new Error('invalid-json'))
      }
      return providerApi.importProviders(data)
    },
    onSuccess: (r) => {
      toast.success(`已导入 ${r.providers} 个供应商、${r.models} 个模型`)
      onImported()
      onClose()
    },
    onError: (e) => { if (e instanceof Error && e.message === 'invalid-json') toast.error('内容不是合法的 JSON') },
  })

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-xl'>
        <DialogHeader>
          <DialogTitle>导入供应商</DialogTitle>
          <DialogDescription>选择导出的 JSON 文件，或直接粘贴内容。同名供应商将被覆盖更新，其余新建。</DialogDescription>
        </DialogHeader>
        <div className='flex items-center gap-2'>
          <input
            ref={fileRef}
            type='file'
            accept='.json,application/json'
            className='hidden'
            onChange={(e) => {
              const f = e.target.files?.[0]
              if (f) readFile(f)
              e.target.value = ''
            }}
          />
          <Button type='button' size='sm' variant='outline' onClick={() => fileRef.current?.click()}>
            <Upload />选择文件
          </Button>
          {fileName && <span className='truncate text-xs text-muted-foreground'>{fileName}</span>}
        </div>
        <Textarea
          className='h-72 font-mono text-xs'
          placeholder='{"version":1,"providers":[…]}'
          value={text}
          onChange={(e) => { setText(e.target.value); setFileName('') }}
        />
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button disabled={!text.trim() || importing.isPending} onClick={() => importing.mutate()}>
            {importing.isPending && <Loader2 className='animate-spin' />}确定
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
