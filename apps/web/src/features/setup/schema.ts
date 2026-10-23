import { z } from 'zod'
import type { SetupDatabaseInput, SetupStatus } from '@/api/types'

const usernameRe = /^[A-Za-z0-9][A-Za-z0-9_.@-]{1,62}$/

export const sslModes = ['disable', 'allow', 'prefer', 'require', 'verify-ca', 'verify-full'] as const

// 管理员用户名/密码规则与「用户管理」一致；远程数据库字段仅在选择 remote 时必填。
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
    })
    .superRefine((v, ctx) => {
      const add = (path: string, message: string) => ctx.addIssue({ code: 'custom', path: [path], message })
      if (opts.tokenRequired && !v.token.trim()) add('token', '请输入安装令牌')
      if (v.sessionSecret && v.sessionSecret.length < 16)
        add('sessionSecret', '会话密钥至少 16 个字符')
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
export const defaultSetupValues = (status: Pick<SetupStatus, 'localDatabaseAvailable' | 'databasePrefill' | 'sessionSecret'>): SetupFormValues => {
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
