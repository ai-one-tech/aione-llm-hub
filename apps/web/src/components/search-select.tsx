import { useState, type ReactNode } from 'react'
import { Check, ChevronsUpDown } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@/components/ui/command'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'

/**
 * hint：靠右的等宽辅助信息；desc：靠右的说明文字（普通字体）；
 * tag：列表项及触发器里最前面的标签（如类型 Badge）；group：分组标题（同组连续展示）；itemLabel：列表项里显示的文案（缺省用 label，触发器始终用 label）。
 */
export type SearchOption = {
  value: string; label: string; hint?: string; desc?: string; keywords?: string
  group?: string; itemLabel?: string; tag?: ReactNode
}

type Props = {
  value: string
  onChange: (v: string) => void
  options: SearchOption[]
  allLabel: string
  placeholder?: string
  /** 是否提供「空值」选项（allLabel）；必填字段传 false，allLabel 仅作触发器占位 */
  allowEmpty?: boolean
  disabled?: boolean
  /** 大尺寸弹窗（固定 600×450），用于模型这类长列表；默认宽度随内容自适应（不小于触发器）、高度自适应 */
  large?: boolean
  /** value 非空但在 options 中找不到时，触发器显示的文案（如已停用/已删除的选项） */
  missingLabel?: string
}

/** 可搜索的单选下拉：value 为空串表示「全部」；搜索匹配 label / hint / keywords。 */
export function SearchSelect({ value, onChange, options, allLabel, placeholder = '搜索…', allowEmpty = true, disabled, large = false, missingLabel }: Props) {
  const [open, setOpen] = useState(false)
  const [tab, setTab] = useState('') // 供应商 tab：空串 = 全部
  const cur = options.find((o) => o.value === value)
  const missing = !cur && !!value && !!missingLabel
  const pick = (v: string) => { onChange(v); setOpen(false) }
  // tab 数据：各分组及数量（仅在存在 2 个及以上分组时展示）
  const tabCounts = new Map<string, number>()
  for (const o of options) if (o.group) tabCounts.set(o.group, (tabCounts.get(o.group) ?? 0) + 1)
  const showTabs = tabCounts.size > 1
  const activeTab = showTabs && tabCounts.has(tab) ? tab : ''
  // 按 group 归并，保持首次出现顺序；无 group 的归入无标题的一组
  const groups = new Map<string, SearchOption[]>()
  for (const o of activeTab ? options.filter((x) => x.group === activeTab) : options) {
    const g = o.group ?? ''
    groups.set(g, [...(groups.get(g) ?? []), o])
  }
  return (
    <Popover open={open} onOpenChange={(o) => { setOpen(o); if (!o) setTab('') }}>
      <PopoverTrigger asChild>
        <Button variant='outline' role='combobox' disabled={disabled} className='w-full justify-between font-normal'>
          <span className={cn('flex min-w-0 items-center gap-2', (!cur || missing) && 'text-muted-foreground')}>
            {cur?.tag}
            <span className='truncate'>{cur ? cur.label : missing ? missingLabel : allLabel}</span>
          </span>
          <ChevronsUpDown className='size-4 shrink-0 opacity-50' />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        className={cn(
          'max-h-(--radix-popover-content-available-height) max-w-[92vw] p-0',
          large ? 'h-112.5 w-150' : 'w-max min-w-(--radix-popover-trigger-width)',
        )}
        align='start'
      >
        {/* 连续子串匹配（不区分大小写），空格分隔的多个词需全部命中（AND），替代 cmdk 默认的模糊匹配 */}
        <Command
          filter={(v, search) => {
            const text = v.toLowerCase()
            return search.toLowerCase().split(/\s+/).filter(Boolean).every((w) => text.includes(w)) ? 1 : 0
          }}
        >
          <CommandInput placeholder={placeholder} />
          {showTabs && (
            <div
              className='flex w-0 min-w-full gap-1.5 overflow-x-auto border-b px-2 pt-1.5 pb-3.5 [scrollbar-width:thin]'
              onWheel={(e) => { if (e.deltaY) e.currentTarget.scrollLeft += e.deltaY }}
            >
              {[['', '全部', options.length] as const, ...[...tabCounts].map(([g, n]) => [g, g, n] as const)].map(([g, label, n]) => (
                <button
                  key={g || '__all__'}
                  type='button'
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => setTab(g)}
                  className={cn(
                    'shrink-0 rounded-full px-2.5 py-0.5 text-xs whitespace-nowrap transition-colors',
                    activeTab === g ? 'bg-primary text-primary-foreground' : 'bg-muted text-muted-foreground hover:bg-accent hover:text-accent-foreground',
                  )}
                >
                  {label} <span className='opacity-70'>{n}</span>
                </button>
              ))}
            </div>
          )}
          <CommandList className={large ? 'max-h-none min-h-0 flex-1' : 'max-h-72'}>
            <CommandEmpty>无匹配项</CommandEmpty>
            {allowEmpty && (
              <CommandGroup>
                <CommandItem value={`__all__ ${allLabel}`} onSelect={() => pick('')}>
                  <Check className={cn('size-4', value ? 'opacity-0' : 'opacity-100')} />{allLabel}
                </CommandItem>
              </CommandGroup>
            )}
            {[...groups].map(([g, list]) => (
              <CommandGroup key={g} heading={g || undefined}>
                {list.map((o) => (
                  <CommandItem key={o.value} value={`${o.label} ${o.desc ?? ''} ${o.hint ?? ''} ${o.keywords ?? ''}`} onSelect={() => pick(o.value)}>
                    <Check className={cn('size-4', value === o.value ? 'opacity-100' : 'opacity-0')} />
                    {o.tag}
                    <span className={cn('min-w-0', large && 'truncate')}>{o.itemLabel ?? o.label}</span>
                    {o.desc && <span className='ms-auto shrink-0 ps-4 text-xs whitespace-nowrap text-muted-foreground'>{o.desc}</span>}
                    {o.hint && <span className='ms-auto shrink-0 ps-6 font-mono text-xs whitespace-nowrap text-muted-foreground'>{o.hint}</span>}
                  </CommandItem>
                ))}
              </CommandGroup>
            ))}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}
