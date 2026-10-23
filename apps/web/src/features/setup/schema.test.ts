import { describe, expect, it } from 'vitest'
import { defaultSetupValues, makeSetupSchema, toDatabaseInput, type SetupFormValues } from './schema'

const base = (over: Partial<SetupFormValues> = {}): SetupFormValues => ({
  ...defaultSetupValues({ localDatabaseAvailable: true, sessionSecret: '' }),
  adminPassword: 'password123',
  confirmPassword: 'password123',
  ...over,
})

const issues = (v: SetupFormValues, tokenRequired = false) => {
  const r = makeSetupSchema({ tokenRequired }).safeParse(v)
  return r.success ? [] : r.error.issues.map((i) => i.path.join('.'))
}

describe('setup schema', () => {
  it('本地数据库无需填写连接信息', () => {
    expect(issues(base())).toEqual([])
    expect(toDatabaseInput(base())).toEqual({ dbType: 'local' })
  })

  it('密码过短或不一致给出具体字段', () => {
    expect(issues(base({ adminPassword: 'short', confirmPassword: 'short' }))).toContain('adminPassword')
    expect(issues(base({ confirmPassword: 'different1' }))).toContain('confirmPassword')
  })

  it('用户名规则与用户管理一致', () => {
    expect(issues(base({ adminUsername: '-bad' }))).toContain('adminUsername')
    expect(issues(base({ adminUsername: 'a' }))).toContain('adminUsername')
    expect(issues(base({ adminUsername: 'ops.admin@x' }))).toEqual([])
  })

  it('远程数据库必填项为空时不通过', () => {
    const got = issues(base({ dbType: 'remote', host: '', user: '', database: '', port: '0' }))
    expect(got).toEqual(expect.arrayContaining(['host', 'user', 'database', 'port']))
  })

  it('远程数据库输入转换为接口入参', () => {
    const v = base({ dbType: 'remote', host: ' db ', port: '5433', user: 'u', password: 'p', database: 'd', sslMode: 'require' })
    expect(issues(v)).toEqual([])
    expect(toDatabaseInput(v)).toEqual({ dbType: 'remote', host: 'db', port: 5433, user: 'u', password: 'p', database: 'd', sslMode: 'require' })
  })

  it('配置了安装令牌时必填', () => {
    expect(issues(base(), true)).toContain('token')
    expect(issues(base({ token: 'tok' }), true)).toEqual([])
  })

  it('未提供内置数据库时默认选远程', () => {
    expect(defaultSetupValues({ localDatabaseAvailable: false, sessionSecret: '' }).dbType).toBe('remote')
  })

  it('已配置 DATABASE_URL / SESSION_SECRET 时回填页面', () => {
    const v = defaultSetupValues({
      localDatabaseAvailable: true,
      databasePrefill: { host: 'db', port: 5433, user: 'u', database: 'd', sslMode: 'require', password: 'pw' },
      sessionSecret: 'abcdefghijklmnop',
    })
    expect(v).toMatchObject({ dbType: 'remote', host: 'db', port: '5433', user: 'u', database: 'd', sslMode: 'require', password: 'pw', sessionSecret: 'abcdefghijklmnop' })
  })

  it('会话密钥：留空通过，自定义过短不通过', () => {
    const s = (sessionSecret: string) => issues(base({ sessionSecret }), false)
    expect(s('')).toEqual([])
    expect(s('short')).toContain('sessionSecret')
    expect(s('a-custom-secret-123456')).toEqual([])
  })
})
