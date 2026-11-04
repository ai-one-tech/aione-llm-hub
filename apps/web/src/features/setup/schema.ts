import { z } from 'zod'
import type { SetupDatabaseInput, SetupInitializeInput, SetupStatus } from '@/api/types'

const usernameRe = /^[A-Za-z0-9][A-Za-z0-9_.@-]{1,62}$/

export const sslModes = ['disable', 'allow', 'prefer', 'require', 'verify-ca', 'verify-full'] as const

// 管理员用户名/密码规则与「用户」一致；远程数据库字段仅在选择 remote 时必填。
export function makeSetupSchema(opts: { tokenRequired: boolean }) {
  return z
    .object({
      token: z.string(),
      adminUsername: z.string().regex(usernameRe, '以字母或数字开头，仅含字母、数字及 _ . @ -，长度 2~63'),
      adminPassword: z.string().min(8, '密码至少 8 位').max(72, '密码最多 72 位'),
      confirmPassword: z.string(),
      dbType: z.enum(['local', 'remote']),
      host: z.string(),
      port: z.string(),
      user: z.string(),
      password: z.string(),
      database: z.string(),
      sslMode: z.enum(sslModes),
      // 留空：沿用已有值或自动生成；否则按自定义值校验
      sessionSecret: z.string(),
      // 邮件服务（注册验证码）：全部留空表示不配置
      emailEndpoint: z.string(),
      emailApiKey: z.string(),
      emailFromAddress: z.string(),
      emailFromName: z.string(),
    })
    .superRefine((v, ctx) => {
      const add = (path: string, message: string) => ctx.addIssue({ code: 'custom', path: [path], message })
      if (opts.tokenRequired && !v.token.trim()) add('token', '请输入安装令牌')
      if (v.sessionSecret && v.sessionSecret.length < 16)
        add('sessionSecret', '会话密钥至少 16 个字符')
      const mailFilled = [v.emailEndpoint, v.emailApiKey, v.emailFromAddress].filter((x) => x.trim()).length
      if (mailFilled > 0 && mailFilled < 3) {
        if (!v.emailEndpoint.trim()) add('emailEndpoint', '请输入邮件服务地址')
        if (!v.emailApiKey.trim()) add('emailApiKey', '请输入 API Key')
        if (!v.emailFromAddress.trim()) add('emailFromAddress', '请输入发件人邮箱')
      }
      if (v.emailEndpoint.trim() && !/^https?:\/\/[^/]+/i.test(v.emailEndpoint.trim()))
        add('emailEndpoint', '必须是 http(s) 地址')
      if (v.emailFromAddress.trim() && !z.string().email().safeParse(v.emailFromAddress.trim()).success)
        add('emailFromAddress', '邮箱格式不正确')
      if (v.adminPassword !== v.confirmPassword) add('confirmPassword', '两次输入的密码不一致')
      if (v.dbType === 'remote') {
        if (!v.host.trim()) add('host', '请输入数据库地址')
        const port = Number(v.port)
        if (!Number.isInteger(port) || port < 1 || port > 65535) add('port', '端口必须在 1-65535 之间')
        if (!v.user.trim()) add('user', '请输入数据库用户')
        if (!v.database.trim()) add('database', '请输入数据库名称')
      }
    })
}

export type SetupFormValues = z.infer<ReturnType<typeof makeSetupSchema>>

// 已配置 DATABASE_URL / SESSION_SECRET 时回填到页面。
export const defaultSetupValues = (status: Pick<SetupStatus, 'localDatabaseAvailable' | 'databasePrefill' | 'sessionSecret' | 'email'>): SetupFormValues => {
  const pf = status.databasePrefill
  return {
    token: '',
    adminUsername: 'admin',
    adminPassword: '',
    confirmPassword: '',
    dbType: pf || !status.localDatabaseAvailable ? 'remote' : 'local',
    host: pf?.host ?? '',
    port: String(pf?.port ?? 5432),
    user: pf?.user ?? '',
    password: pf?.password ?? '',
    database: pf?.database ?? '',
    sslMode: (sslModes as readonly string[]).includes(pf?.sslMode ?? '') ? (pf!.sslMode as (typeof sslModes)[number]) : 'prefer',
    sessionSecret: status.sessionSecret || '',
    emailEndpoint: status.email?.endpoint ?? '',
    emailApiKey: status.email?.apiKey ?? '',
    emailFromAddress: status.email?.fromAddress ?? '',
    emailFromName: status.email?.fromName ?? '',
  }
}

// 本地数据库只传类型，连接信息由部署方提供，浏览器不接触。
export function toDatabaseInput(v: SetupFormValues): SetupDatabaseInput {
  if (v.dbType === 'local') return { dbType: 'local' }
  return {
    dbType: 'remote',
    host: v.host.trim(),
    port: Number(v.port),
    user: v.user.trim(),
    password: v.password,
    database: v.database.trim(),
    sslMode: v.sslMode,
  }
}

// 邮件配置全部留空时不提交，沿用已有配置。
export function toEmailInput(v: SetupFormValues): SetupInitializeInput['email'] {
  const email = {
    endpoint: v.emailEndpoint.trim(),
    apiKey: v.emailApiKey.trim(),
    fromAddress: v.emailFromAddress.trim(),
    fromName: v.emailFromName.trim(),
  }
  return email.endpoint || email.apiKey || email.fromAddress ? email : undefined
}
