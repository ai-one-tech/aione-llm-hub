import { useState } from 'react'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { ScrollArea } from '@/components/ui/scroll-area'

export type AssignOption = { id: number; label: string; sub?: string; people?: string[] }

type Props = {
  open: boolean
  title: string
  options: AssignOption[]
  initial: number[]
  emptyText: string
  isPending: boolean
  onSave: (ids: number[]) => void
  onClose: () => void
}

// 多选分配弹窗：整体替换式保存。每次打开时由外层 key 重置勾选状态。
export function AssignDialog({ open, title, options, initial, emptyText, isPending, onSave, onClose }: Props) {
  const [picked, setPicked] = useState<Set<number>>(() => new Set(initial))
  const toggle = (id: number, on: boolean) =>
    setPicked((s) => {
      const n = new Set(s)
      if (on) n.add(id)
      else n.delete(id)
      return n
    })
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-2xl'>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        {options.length === 0 ? (
          <p className='py-6 text-center text-sm text-muted-foreground'>{emptyText}</p>
        ) : (
          <ScrollArea className='max-h-[60vh] rounded-md border'>
            <div className='space-y-1 p-2'>
              {options.map((o) => (
                <label key={o.id} className='flex cursor-pointer items-center gap-3 rounded px-2 py-1.5 hover:bg-muted'>
                  <Checkbox checked={picked.has(o.id)} onCheckedChange={(v) => toggle(o.id, v === true)} />
                  <span className='text-sm'>{o.label}</span>
                  {o.sub && <span className='font-mono text-xs text-muted-foreground'>{o.sub}</span>}
                  {o.people && (
                    <span className='ms-auto max-w-[55%] truncate text-xs text-muted-foreground' title={o.people.join('、')}>
                      {o.people.length === 0 ? '无成员' : o.people.join('、')}
                    </span>
                  )}
                </label>
              ))}
            </div>
          </ScrollArea>
        )}
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button disabled={isPending} onClick={() => onSave([...picked])}>保存</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
