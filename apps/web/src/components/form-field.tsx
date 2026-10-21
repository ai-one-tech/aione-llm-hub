import { Label } from '@/components/ui/label'

type FieldProps = {
  label: string
  error?: string
  hint?: string
  required?: boolean
  children: React.ReactNode
}

/** 表单项：标签 + 控件 + 错误/提示文案。 */
export function Field({ label, error, hint, required, children }: FieldProps) {
  return (
    <div className='space-y-1.5'>
      <Label>
        {label}
        {required && <span className='text-destructive'> *</span>}
      </Label>
      {children}
      {hint && !error && <p className='text-xs text-muted-foreground'>{hint}</p>}
      {error && <p className='text-xs text-destructive'>{error}</p>}
    </div>
  )
}
