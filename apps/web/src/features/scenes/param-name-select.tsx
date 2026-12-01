import { useState } from 'react'
import { Check, ChevronsUpDown } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@/components/ui/command'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'

type Props = {
  value: string
  onChange: (v: string) => void
  /** 参数名 → 描述 */
  options: Record<string, string>
}

/** 可搜索的参数名选择器：列表项展示描述，搜索同时匹配名称与描述；未收录的名称可直接输入后作为自定义参数使用。 */
export function ParamNameSelect({ value, onChange, options }: Props) {
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const q = query.trim()
  const pick = (v: string) => { onChange(v); setOpen(false) }
  return (
    <Popover open={open} onOpenChange={(o) => { setOpen(o); if (!o) setQuery('') }}>
      <PopoverTrigger asChild>
        <Button variant='outline' role='combobox' className='w-full justify-between font-mono text-sm font-normal'>
          <span className={cn('truncate', !value && 'font-sans text-muted-foreground')}>{value || '参数名'}</span>
          <ChevronsUpDown className='size-4 shrink-0 opacity-50' />
        </Button>
      </PopoverTrigger>
      <PopoverContent align='start' className='w-96 max-w-[92vw] p-0'>
        <Command>
          <CommandInput placeholder='搜索参数名 / 说明，或直接输入自定义名称…' value={query} onValueChange={setQuery} />
          <CommandList className='max-h-80'>
            <CommandEmpty>无匹配项</CommandEmpty>
            <CommandGroup>
              {q && !(q in options) && (
                <CommandItem forceMount value={`__custom__ ${q}`} onSelect={() => pick(q)}>
                  <Check className='size-4 opacity-0' />
                  <span>使用自定义参数 <span className='font-mono'>{q}</span></span>
                </CommandItem>
              )}
              {Object.entries(options).map(([name, desc]) => (
                <CommandItem key={name} value={`${name} ${desc}`} onSelect={() => pick(name)} className='items-start'>
                  <Check className={cn('mt-0.5 size-4 shrink-0', value === name ? 'opacity-100' : 'opacity-0')} />
                  <div className='min-w-0'>
                    <div className='font-mono text-sm'>{name}</div>
                    <div className='text-xs whitespace-normal text-muted-foreground'>{desc}</div>
                  </div>
                </CommandItem>
              ))}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}
