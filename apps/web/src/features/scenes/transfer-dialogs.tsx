import { useRef, useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Loader2, Upload } from 'lucide-react'
import { toast } from 'sonner'
import { sceneApi, type SceneImportResult, type SceneModelRef, type SceneTransfer } from '@/api/client'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { refKey } from './ref-key'
import { UnresolvedPicker } from './unresolved-picker'


export function ImportDialog({ onClose, onImported }: { onClose: () => void; onImported: () => void }) {
  const fileRef = useRef<HTMLInputElement>(null)
  const [fileName, setFileName] = useState('')
  const [data, setData] = useState<SceneTransfer | null>(null)
  const [unresolved, setUnresolved] = useState<SceneModelRef[]>([])
  const [picked, setPicked] = useState<Record<string, number>>({})
  const [result, setResult] = useState<SceneImportResult | null>(null)

  const run = useMutation({
    mutationFn: (d: SceneTransfer) => sceneApi.importScenes(d),
    onSuccess: (r) => {
      if (r.unresolved.length > 0) {
        setUnresolved(r.unresolved)
        return
      }
      setUnresolved([])
      setResult(r)
      if (r.imported.length > 0) onImported()
    },
  })

  const readFile = async (f: File) => {
    try {
      const parsed = JSON.parse(await f.text()) as SceneTransfer
      if (!parsed || !Array.isArray(parsed.scenes)) throw new Error('bad')
      setData(parsed)
      setFileName(f.name)
      setUnresolved([])
      setPicked({})
      setResult(null)
    } catch {
      toast.error('文件不是合法的场景导出文件')
    }
  }

  const retryWithMappings = () => {
    if (!data) return
    run.mutate({
      ...data,
      modelMappings: unresolved.map((r) => ({ ...r, targetModelId: picked[refKey(r)] })),
    })
  }

  const allPicked = unresolved.every((r) => picked[refKey(r)])

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className={result ? 'sm:max-w-4xl' : 'sm:max-w-xl'}>
        <DialogHeader>
          <DialogTitle>导入场景</DialogTitle>
          <DialogDescription>
            选择导出的 JSON 文件。编码已存在的场景将被忽略；模型按供应商协议类型 + 地址 + 上游模型标识匹配。
          </DialogDescription>
        </DialogHeader>

        {result ? (
          <div className='space-y-3 text-sm'>
            <p>已导入 {result.imported.length} 个场景{result.skipped.length > 0 && `，忽略 ${result.skipped.length} 个`}。</p>
            <div className='max-h-[55vh] overflow-auto rounded-md border'>
              <table className='w-full text-sm'>
                <thead className='sticky top-0 z-10 bg-muted'>
                  <tr className='border-b text-left'>
                    <th className='h-9 px-3 font-medium whitespace-nowrap'>场景编码</th>
                    <th className='h-9 px-3 font-medium whitespace-nowrap'>名称</th>
                    <th className='h-9 px-3 font-medium whitespace-nowrap'>结果</th>
                    <th className='h-9 px-3 font-medium whitespace-nowrap'>说明</th>
                  </tr>
                </thead>
                <tbody>
                  {result.imported.map((code) => (
                    <tr key={`i-${code}`} className='border-b last:border-b-0'>
                      <td className='px-3 py-2 font-mono text-xs break-all'>{code}</td>
                      <td className='px-3 py-2 text-muted-foreground'>-</td>
                      <td className='px-3 py-2 whitespace-nowrap text-green-600'>已导入</td>
                      <td className='px-3 py-2 text-muted-foreground'>-</td>
                    </tr>
                  ))}
                  {result.skipped.map((s) => (
                    <tr key={`s-${s.sceneCode}`} className='border-b last:border-b-0'>
                      <td className='px-3 py-2 font-mono text-xs break-all'>{s.sceneCode}</td>
                      <td className='px-3 py-2'>{s.name}</td>
                      <td className='px-3 py-2 whitespace-nowrap text-muted-foreground'>已忽略</td>
                      <td className='px-3 py-2'>{s.reason}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        ) : unresolved.length > 0 ? (
          <div className='space-y-3'>
            <p className='text-sm text-destructive'>
              以下模型在当前工作空间找不到。可选择已有模型替代；或暂不导入，手动添加这些供应商与模型后重试。
            </p>
            <UnresolvedPicker items={unresolved} picked={picked} onPick={(k, id) => setPicked((c) => ({ ...c, [k]: id }))} />
          </div>
        ) : (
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
            {fileName && <span className='truncate text-xs text-muted-foreground'>{fileName}（{data?.scenes.length} 个场景）</span>}
          </div>
        )}

        <DialogFooter>
          {result ? (
            <Button onClick={onClose}>完成</Button>
          ) : unresolved.length > 0 ? (
            <>
              <Button variant='outline' onClick={onClose}>暂不导入</Button>
              <Button disabled={!allPicked || run.isPending} onClick={retryWithMappings}>
                {run.isPending && <Loader2 className='animate-spin' />}使用所选模型并导入
              </Button>
            </>
          ) : (
            <>
              <Button variant='outline' onClick={onClose}>取消</Button>
              <Button disabled={!data || run.isPending} onClick={() => data && run.mutate(data)}>
                {run.isPending && <Loader2 className='animate-spin' />}导入
              </Button>
            </>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
