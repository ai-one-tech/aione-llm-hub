import { useState } from 'react'
import { Check, ChevronsUpDown } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@/components/ui/command'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'

/** hint：靠右的等宽辅助信息；desc：靠右的说明文字（普通字体） */
export type SearchOption = { value: string; label: string; hint?: string; desc?: string; keywords?: string }

type Props = {
  value: string
  onChange: (v: string) => void
  options: SearchOption[]
  allLabel: string
  placeholder?: string
}

/** 可搜索的单选下拉：value 为空串表示「全部」；搜索匹配 label / hint / keywords。 */
export function SearchSelect({ value, onChange, options, allLabel, placeholder = '搜索…' }: Props) {
  const [open, setOpen] = useState(false)
  const cur = options.find((o) => o.value === value)
  const pick = (v: string) => { onChange(v); setOpen(false) }
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button variant='outline' role='combobox' className='w-full justify-between font-normal'>
          <span className={cn('truncate', !cur && 'text-muted-foreground')}>{cur ? cur.label : allLabel}</span>
          <ChevronsUpDown className='size-4 shrink-0 opacity-50' />
        </Button>
      </PopoverTrigger>
      <PopoverContent className='w-(--radix-popover-trigger-width) min-w-64 p-0' align='start'>
        <Command>
          <CommandInput placeholder={placeholder} />
          <CommandList>
            <CommandEmpty>无匹配项</CommandEmpty>
            <CommandGroup>
              <CommandItem value={`__all__ ${allLabel}`} onSelect={() => pick('')}>
                <Check className={cn('size-4', value ? 'opacity-0' : 'opacity-100')} />{allLabel}
              </CommandItem>
              {options.map((o) => (
                <CommandItem key={o.value} value={`${o.label} ${o.desc ?? ''} ${o.hint ?? ''} ${o.keywords ?? ''}`} onSelect={() => pick(o.value)}>
                  <Check className={cn('size-4', value === o.value ? 'opacity-100' : 'opacity-0')} />
                  <span className='truncate'>{o.label}</span>
                  {o.desc && <span className='ms-auto min-w-0 truncate ps-4 text-xs text-muted-foreground'>{o.desc}</span>}
                  {o.hint && <span className='ms-auto ps-2 font-mono text-xs text-muted-foreground'>{o.hint}</span>}
                </CommandItem>
              ))}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}
