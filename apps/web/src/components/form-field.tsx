import { Label } from '@/components/ui/label'

type FieldProps = {
  label: string
  error?: string
  hint?: React.ReactNode
  /** 标签行内、紧跟在标签（及必填星号）后面的说明 */
  desc?: string
  required?: boolean
  children: React.ReactNode
}

/** 表单项：标签 + 控件 + 错误/提示文案。 */
export function Field({ label, error, hint, desc, required, children }: FieldProps) {
  return (
    <div className='space-y-1.5'>
      <Label>
        {label}
        {required && <span className='text-destructive'> *</span>}
        {desc && <span className='ms-2 text-xs font-normal text-muted-foreground'>（{desc}）</span>}
      </Label>
      {children}
      {hint && !error && <p className='text-xs text-muted-foreground'>{hint}</p>}
      {error && <p data-field-error className='text-xs text-destructive'>{error}</p>}
    </div>
  )
}
