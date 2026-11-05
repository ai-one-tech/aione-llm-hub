import { useRef, useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Download, Loader2, Upload } from 'lucide-react'
import { toast } from 'sonner'
import { sceneApi, type SceneExcelReport, type SceneExcelRow } from '@/api/client'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { saveBlob } from './export'
import { refKey } from './ref-key'
import { UnresolvedPicker } from './unresolved-picker'

const STATUS: Record<SceneExcelRow['status'], { label: string; variant: 'default' | 'secondary' | 'destructive' | 'outline' }> = {
  ok: { label: '可导入', variant: 'secondary' },
  skip: { label: '忽略', variant: 'outline' },
  error: { label: '有错误', variant: 'destructive' },
  imported: { label: '已导入', variant: 'default' },
  failed: { label: '导入失败', variant: 'destructive' },
}

export function ExcelImportDialog({ onClose, onImported }: { onClose: () => void; onImported: () => void }) {
  const fileRef = useRef<HTMLInputElement>(null)
  const [file, setFile] = useState<File | null>(null)
  const [report, setReport] = useState<SceneExcelReport | null>(null)
  const [done, setDone] = useState(false)
  const [picked, setPicked] = useState<Record<string, number>>({})

  const mappings = () =>
    (report?.unresolved ?? []).filter((r) => picked[refKey(r)]).map((r) => ({ ...r, targetModelId: picked[refKey(r)] }))

  const preview = useMutation({
    mutationFn: (f: File) => sceneApi.previewExcel(f, mappings()),
    onSuccess: (r) => { setReport(r); setDone(false) },
  })
  const commit = useMutation({
    mutationFn: (f: File) => sceneApi.importExcel(f, mappings()),
    onSuccess: (r) => {
      setReport(r)
      if (r.imported > 0) { setDone(true); onImported() }
      else toast.error('导入未执行，请查看明细')
    },
  })
  const tpl = useMutation({
    mutationFn: sceneApi.excelTemplate,
    onSuccess: (b) => saveBlob(b, 'scene-import-template.xlsx'),
  })

  const pick = (f: File) => { setFile(f); setReport(null); setDone(false); setPicked({}); preview.mutate(f) }
  const canImport = !!report && !done && report.errors === 0 && report.ok > 0
  const busy = preview.isPending || commit.isPending

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-3xl'>
        <DialogHeader>
          <DialogTitle>导入场景（Excel）</DialogTitle>
          <DialogDescription>
            先下载模板，第 1 行为各列填写说明，第 2 行为表头，第 3 行起填写数据；每行一个场景，所填版本导入后直接生效。选择文件后会先预检，通过后才可导入。
          </DialogDescription>
        </DialogHeader>
        <div className='flex flex-wrap items-center gap-2'>
          <Button type='button' size='sm' variant='outline' disabled={tpl.isPending} onClick={() => tpl.mutate()}><Download />下载模板</Button>
          <input
            ref={fileRef}
            type='file'
            accept='.xlsx'
            className='hidden'
            onChange={(e) => { const f = e.target.files?.[0]; if (f) pick(f); e.target.value = '' }}
          />
          <Button type='button' size='sm' variant='outline' disabled={busy} onClick={() => fileRef.current?.click()}><Upload />选择文件</Button>
          {preview.isPending && <span className='flex items-center gap-1 text-xs text-muted-foreground'><Loader2 className='size-3.5 animate-spin' />预检中…</span>}
          {file && <span className='truncate text-xs text-muted-foreground'>{file.name}</span>}
        </div>

        {report && (
          <div className='space-y-3'>
            <p className='text-sm'>
              {done ? '导入完成：' : '预检结果：'}
              {done ? `已导入 ${report.imported} 个` : `可导入 ${report.ok} 个`}
              ，忽略 {report.skipped} 个，错误 {report.errors} 个
              {!done && report.errors > 0 && <span className='text-destructive'>（修正后重新选择文件，或为找不到的模型选择替代）</span>}
            </p>
            {report.unresolved.length > 0 && !done && (
              <div className='space-y-2'>
                <p className='text-sm text-destructive'>以下模型在当前工作空间找不到，可选择已有模型替代后重新预检：</p>
                <UnresolvedPicker items={report.unresolved} picked={picked} onPick={(k, id) => setPicked((c) => ({ ...c, [k]: id }))} />
                <Button size='sm' variant='outline' disabled={busy || !file || mappings().length === 0} onClick={() => file && preview.mutate(file)}>
                  {preview.isPending && <Loader2 className='animate-spin' />}重新预检
                </Button>
              </div>
            )}
            <div className='max-h-72 overflow-y-auto rounded-md border'>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className='w-14'>行</TableHead>
                    <TableHead>场景编码</TableHead>
                    <TableHead>名称</TableHead>
                    <TableHead className='w-24'>状态</TableHead>
                    <TableHead>说明</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {report.rows.map((r) => (
                    <TableRow key={r.row}>
                      <TableCell>{r.row}</TableCell>
                      <TableCell className='font-mono text-xs'>{r.sceneCode || '自动生成'}</TableCell>
                      <TableCell>{r.name}</TableCell>
                      <TableCell><Badge variant={STATUS[r.status].variant}>{STATUS[r.status].label}</Badge></TableCell>
                      <TableCell className='whitespace-normal text-xs text-muted-foreground'>{r.reason}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          </div>
        )}

        <DialogFooter>
          {done ? (
            <Button onClick={onClose}>完成</Button>
          ) : (
            <>
              <Button variant='outline' onClick={onClose}>取消</Button>
              <Button disabled={!canImport || busy || !file} onClick={() => file && commit.mutate(file)}>
                {commit.isPending && <Loader2 className='animate-spin' />}确认导入
              </Button>
            </>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
