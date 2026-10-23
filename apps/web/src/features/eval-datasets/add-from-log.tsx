import { useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { FlaskConical } from 'lucide-react'
import { toast } from 'sonner'
import { evalDatasetApi } from '@/api/client'
import { useWorkspaceId } from '@/hooks/use-workspace'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { SearchSelect } from '@/components/search-select'

/** 日志详情页「加入评测集」：仅可选与该日志同一 Scene 的评测集。 */
export function AddLogToDataset({ logId, sceneId, sceneCode }: { logId: number; sceneId: number; sceneCode: string }) {
  const ws = useWorkspaceId()
  const [open, setOpen] = useState(false)
  const [datasetId, setDatasetId] = useState('')
  const datasets = useQuery({
    queryKey: ['eval-datasets', ws, 'scene', sceneId],
    queryFn: () => evalDatasetApi.list(sceneId),
    enabled: open && ws != null,
  })
  const add = useMutation({
    mutationFn: () => evalDatasetApi.fromLogs(Number(datasetId), { logIds: [logId] }),
    onSuccess: (r) => {
      toast.success(r.added > 0 ? '已加入评测集' : '评测集中已有相同输入，已跳过')
      setOpen(false)
    },
  })
  return (
    <>
      <Button size='sm' variant='outline' onClick={() => setOpen(true)}><FlaskConical />加入评测集</Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className='sm:max-w-md'>
          <DialogHeader>
            <DialogTitle>加入评测集</DialogTitle>
            <DialogDescription>复制该次调用的输入变量为评测条目（记录来源日志仅作追溯，评测集不依赖日志本体）。仅列出绑定 <span className='font-mono'>{sceneCode}</span> 的评测集。</DialogDescription>
          </DialogHeader>
          <SearchSelect
            value={datasetId}
            onChange={setDatasetId}
            allLabel={datasets.data?.length === 0 ? '该 Scene 暂无评测集，请先创建' : '请选择评测集'}
            options={(datasets.data ?? []).map((d) => ({ value: String(d.id), label: d.name, hint: `${d.itemCount} 条` }))}
          />
          <DialogFooter>
            <Button variant='outline' onClick={() => setOpen(false)}>取消</Button>
            <Button disabled={!datasetId || add.isPending} onClick={() => add.mutate()}>加入</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
