import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { cn } from '@/lib/utils'

type Props = {
  total: number
  page: number
  pageSize: number
  onChange: (page: number, pageSize: number) => void
  pageSizeOptions?: number[]
  /** 左侧内容，缺省显示“共 N 条” */
  left?: React.ReactNode
  className?: string
}

/** 统一的列表分页栏：共 N 条 + 每页条数 + 上一页 / 下一页。 */
export function TablePagination({ total, page, pageSize, onChange, pageSizeOptions = [20, 50, 100], left, className }: Props) {
  const totalPages = Math.max(1, Math.ceil(total / pageSize))
  return (
    <div className={cn('mt-4 flex shrink-0 items-center justify-between gap-4 text-sm text-muted-foreground', className)}>
      {left ?? <span>共 {total} 条</span>}
      <div className='flex items-center gap-2'>
        <span>每页</span>
        <Select value={String(pageSize)} onValueChange={(v) => onChange(1, Number(v))}>
          <SelectTrigger size='sm' className='w-20'><SelectValue /></SelectTrigger>
          <SelectContent>
            {pageSizeOptions.map((n) => <SelectItem key={n} value={String(n)}>{n}</SelectItem>)}
          </SelectContent>
        </Select>
        <span>条</span>
        <Button size='sm' variant='outline' disabled={page <= 1} onClick={() => onChange(page - 1, pageSize)}>上一页</Button>
        <span>{page} / {totalPages}</span>
        <Button size='sm' variant='outline' disabled={page >= totalPages} onClick={() => onChange(page + 1, pageSize)}>下一页</Button>
      </div>
    </div>
  )
}
