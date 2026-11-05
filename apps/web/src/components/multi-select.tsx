import { useState } from 'react'
import { Check, ChevronsUpDown, X } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@/components/ui/command'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import type { SearchOption } from '@/components/search-select'

type Props = {
  value: string[]
  onChange: (v: string[]) => void
  options: SearchOption[]
  emptyLabel: string
  placeholder?: string
}

/** 可搜索的多选下拉：只能从 options 里选；value 中不在 options 内的历史值也会展示，可移除。 */
export function MultiSelect({ value, onChange, options, emptyLabel, placeholder = '搜索…' }: Props) {
  const [open, setOpen] = useState(false)
  const toggle = (v: string) => onChange(value.includes(v) ? value.filter((x) => x !== v) : [...value, v])
  const label = (v: string) => options.find((o) => o.value === v)?.label ?? v
  return (
    <div className='space-y-2'>
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger asChild>
          <Button variant='outline' role='combobox' className='w-full justify-between font-normal'>
            <span className={cn('truncate', !value.length && 'text-muted-foreground')}>
              {value.length ? `已选 ${value.length} 项` : emptyLabel}
            </span>
            <ChevronsUpDown className='size-4 shrink-0 opacity-50' />
          </Button>
        </PopoverTrigger>
        <PopoverContent className='w-(--radix-popover-trigger-width) min-w-64 p-0' align='start'>
          <Command>
            <CommandInput placeholder={placeholder} />
            <CommandList>
              <CommandEmpty>无匹配项</CommandEmpty>
              <CommandGroup>
                {options.map((o) => (
                  <CommandItem key={o.value} value={`${o.label} ${o.hint ?? ''} ${o.desc ?? ''}`} onSelect={() => toggle(o.value)}>
                    <Check className={cn('size-4', value.includes(o.value) ? 'opacity-100' : 'opacity-0')} />
                    {o.tag}
                    <span className='truncate'>{o.label}</span>
                    {o.hint && <span className='ms-auto ps-2 font-mono text-xs text-muted-foreground'>{o.hint}</span>}
                  </CommandItem>
                ))}
              </CommandGroup>
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>
      {value.length > 0 && (
        <div className='flex flex-wrap gap-1'>
          {value.map((v) => (
            <Badge key={v} variant='secondary' className='gap-1'>
              {options.find((o) => o.value === v)?.tag}
              {label(v)}
              <button type='button' aria-label={`移除 ${label(v)}`} onClick={() => toggle(v)}><X className='size-3' /></button>
            </Badge>
          ))}
        </div>
      )}
    </div>
  )
}
