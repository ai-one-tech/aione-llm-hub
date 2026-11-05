import { cn } from '@/lib/utils'

/** 表格滚动容器：占满 fixed 页面的剩余高度，仅表格内部滚动，表头吸顶。 */
export function TableScroll({ className, ...props }: React.ComponentProps<'div'>) {
  return (
    <div
      className={cn(
        'min-h-[240px] flex-1 overflow-auto rounded-md border [&_[data-slot=table-container]]:overflow-visible',
        '[&_thead]:sticky [&_thead]:top-0 [&_thead]:z-10 [&_thead]:bg-background [&_thead]:shadow-[0_1px_0_var(--border)]',
        className
      )}
      {...props}
    />
  )
}
