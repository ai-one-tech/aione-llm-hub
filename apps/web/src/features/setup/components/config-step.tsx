import { useForm, useWatch, Controller } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { ArrowRight } from 'lucide-react'
import type { SetupStatus } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Field } from '@/components/form-field'
import { PasswordInput } from '@/components/password-input'
import { defaultSetupValues, makeSetupSchema, sslModes, type SetupFormValues } from '../schema'

type Props = {
  status: SetupStatus
  initial: SetupFormValues | null
  onNext: (values: SetupFormValues) => void
}

export function ConfigStep({ status, initial, onNext }: Props) {
  const {
    register,
    control,
    handleSubmit,
    formState: { errors },
  } = useForm<SetupFormValues>({
    resolver: zodResolver(makeSetupSchema({ tokenRequired: status.tokenRequired })),
    defaultValues: initial ?? defaultSetupValues(status),
  })
  const dbType = useWatch({ control, name: 'dbType' })

  return (
    <form onSubmit={handleSubmit(onNext)} className='grid gap-6' autoComplete='off'>
      {status.tokenRequired && (
        <Field label='安装令牌' required error={errors.token?.message} hint='部署方通过 SETUP_TOKEN 设置的令牌'>
          <PasswordInput autoComplete='off' {...register('token')} />
        </Field>
      )}

      <section className='grid gap-4'>
        <h3 className='text-sm font-medium'>超级管理员</h3>
        <Field label='用户名' required error={errors.adminUsername?.message}>
          <Input autoComplete='off' {...register('adminUsername')} />
        </Field>
        <div className='grid gap-4 sm:grid-cols-2'>
          <Field label='密码' required error={errors.adminPassword?.message} hint='8~72 位'>
            <PasswordInput autoComplete='new-password' {...register('adminPassword')} />
          </Field>
          <Field label='确认密码' required error={errors.confirmPassword?.message}>
            <PasswordInput autoComplete='new-password' {...register('confirmPassword')} />
          </Field>
        </div>
      </section>

      <section className='grid gap-4'>
        <h3 className='text-sm font-medium'>数据库</h3>
        <Controller
          control={control}
          name='dbType'
          render={({ field }) => (
            <RadioGroup value={field.value} onValueChange={field.onChange} className='gap-3'>
              <Label
                htmlFor='db-local'
                className={`flex items-start gap-3 rounded-md border p-3 ${status.localDatabaseAvailable ? '' : 'opacity-60'}`}
              >
                <RadioGroupItem id='db-local' value='local' disabled={!status.localDatabaseAvailable} className='mt-0.5' />
                <span className='grid gap-1'>
                  <span>本地数据库</span>
                  <span className='text-xs font-normal text-muted-foreground'>
                    {status.localDatabaseAvailable
                      ? '使用随 docker-compose 一起启动的 PostgreSQL，无需填写连接信息（默认连接 postgres:5432）'
                      : '当前部署未提供内置数据库，请使用远程数据库'}
                  </span>
                </span>
              </Label>
              <Label htmlFor='db-remote' className='flex items-start gap-3 rounded-md border p-3'>
                <RadioGroupItem id='db-remote' value='remote' className='mt-0.5' />
                <span className='grid gap-1'>
                  <span>远程数据库</span>
                  <span className='text-xs font-normal text-muted-foreground'>
                    连接已有的 PostgreSQL（版本 13 及以上，需使用非超级用户账号）
                  </span>
                </span>
              </Label>
            </RadioGroup>
          )}
        />

        {dbType === 'remote' && (
          <div className='grid gap-4 rounded-md border p-4'>
            <div className='grid gap-4 sm:grid-cols-[1fr_8rem]'>
              <Field label='地址' required error={errors.host?.message}>
                <Input placeholder='db.example.com' autoComplete='off' {...register('host')} />
              </Field>
              <Field label='端口' required error={errors.port?.message}>
                <Input inputMode='numeric' {...register('port')} />
              </Field>
            </div>
            <div className='grid gap-4 sm:grid-cols-2'>
              <Field label='用户' required error={errors.user?.message}>
                <Input autoComplete='off' {...register('user')} />
              </Field>
              <Field label='密码' error={errors.password?.message}>
                <PasswordInput autoComplete='new-password' {...register('password')} />
              </Field>
            </div>
            <div className='grid gap-4 sm:grid-cols-2'>
              <Field label='数据库名称' required error={errors.database?.message} hint='需已存在，不会自动创建'>
                <Input autoComplete='off' {...register('database')} />
              </Field>
              <Field label='SSL 模式'>
                <Controller
                  control={control}
                  name='sslMode'
                  render={({ field }) => (
                    <Select value={field.value} onValueChange={field.onChange}>
                      <SelectTrigger>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {sslModes.map((m) => (
                          <SelectItem key={m} value={m}>
                            {m}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  )}
                />
              </Field>
            </div>
          </div>
        )}
      </section>

      <section className='grid gap-4'>
        <h3 className='text-sm font-medium'>会话密钥</h3>
        <Field
          label='SESSION_SECRET'
          error={errors.sessionSecret?.message}
          hint={status.sessionSecret ? '已回填当前配置的密钥' : '留空则自动生成并保存；自定义至少 16 个字符'}
        >
          <PasswordInput autoComplete='new-password' {...register('sessionSecret')} />
        </Field>
      </section>

      <Button type='submit' className='justify-self-end'>
        下一步
        <ArrowRight />
      </Button>
    </form>
  )
}
