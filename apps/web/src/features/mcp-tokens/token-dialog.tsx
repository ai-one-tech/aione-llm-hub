import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { Copy } from 'lucide-react'
import { toast } from 'sonner'
import { mcpTokenApi } from '@/api/client'
import type { McpTokenCreated } from '@/api/types'
import { copyText } from '@/lib/clipboard'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/form-field'
import { claudeCodeCommand, jsonConfig, mcpEndpoint } from './snippet'

const schema = z.object({
  name: z.string().trim().min(1, '请输入名称'),
  expireAt: z.string(), // datetime-local，空表示永久
})
type Values = z.infer<typeof schema>

export function TokenDialog({
  open,
  onClose,
  onCreated,
}: {
  open: boolean
  onClose: () => void
  onCreated: (t: McpTokenCreated) => void
}) {
  const { register, handleSubmit, reset, formState: { errors } } = useForm<Values>({
    resolver: zodResolver(schema),
    values: { name: '', expireAt: '' },
  })
  const save = useMutation({
    mutationFn: (v: Values) =>
      mcpTokenApi.create({ name: v.name, expireAt: v.expireAt ? new Date(v.expireAt).toISOString() : null }),
    onSuccess: (t) => {
      toast.success('MCP 令牌已创建')
      reset()
      onCreated(t)
      onClose()
    },
  })
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle>创建 MCP 令牌</DialogTitle>
          <DialogDescription>令牌继承你在当前工作空间的权限，可通过 MCP 管理场景、LLM、日志、密钥与工作空间。</DialogDescription>
        </DialogHeader>
        <form id='mcp-token-form' onSubmit={handleSubmit((v) => save.mutate(v))} className='space-y-4'>
          <Field label='名称' required error={errors.name?.message}>
            <Input placeholder='如 本地 Claude Code' {...register('name')} />
          </Field>
          <Field label='过期时间' hint='建议设置过期时间；留空表示永久有效'>
            <Input type='datetime-local' {...register('expireAt')} />
          </Field>
        </form>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>取消</Button>
          <Button type='submit' form='mcp-token-form' disabled={save.isPending}>创建</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function Snippet({ label, text }: { label: string; text: string }) {
  const copy = async () => {
    if (await copyText(text)) toast.success('已复制')
    else toast.error('复制失败，请手动复制')
  }
  return (
    <div className='space-y-1'>
      <div className='flex items-center justify-between'>
        <span className='text-sm font-medium'>{label}</span>
        <Button variant='outline' size='sm' onClick={copy}><Copy />复制</Button>
      </div>
      <pre className='max-h-40 overflow-auto rounded-md bg-muted p-2 text-xs break-all whitespace-pre-wrap'>{text}</pre>
    </div>
  )
}

/** 展示令牌与客户端配置（创建后或「查看」时使用）。 */
export function TokenRevealDialog({ token, title, onClose }: { token: string | null; title: string; onClose: () => void }) {
  const endpoint = mcpEndpoint(window.location.origin)
  return (
    <Dialog open={!!token} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-xl'>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>令牌等同于你在当前工作空间的权限，请妥善保管；之后可在列表「查看」中再次获取（仅令牌所属用户或超级管理员）。</DialogDescription>
        </DialogHeader>
        {token && (
          <div className='space-y-4'>
            <Snippet label='令牌' text={token} />
            <Snippet label='Claude Code 一行接入' text={claudeCodeCommand(endpoint, token)} />
            <Snippet label='通用 MCP 配置（JSON）' text={jsonConfig(endpoint, token)} />
          </div>
        )}
        <DialogFooter><Button onClick={onClose}>关闭</Button></DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
