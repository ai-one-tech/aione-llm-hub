import { describe, expect, it } from 'vitest'
import { type InputValues, buildUserContent } from './chat'

const vars = [{ name: 'name', required: true }, { name: 'city', required: false, default: '北京' }, { name: 'note' }]
const base: InputValues = { mode: 'form', form: {}, json: '{}', text: '' }

describe('buildUserContent', () => {
  it('变量表单：必填且无默认值缺失时报错', () => {
    expect(buildUserContent(base, vars).error).toContain('name')
  })

  it('变量表单：空值不发送，由网关用默认值补齐', () => {
    const r = buildUserContent({ ...base, form: { name: '张三', city: '', note: '' } }, vars)
    expect(JSON.parse(r.content!)).toEqual({ name: '张三' })
  })

  it('变量表单：场景无变量时发送空对象', () => {
    expect(buildUserContent(base, []).content).toBe('{}')
  })

  it('JSON 模式：必须是对象', () => {
    expect(buildUserContent({ ...base, mode: 'json', json: '[1]' }, vars).error).toBeTruthy()
    expect(buildUserContent({ ...base, mode: 'json', json: 'oops' }, vars).error).toBeTruthy()
    expect(buildUserContent({ ...base, mode: 'json', json: '{"a":1}' }, vars).content).toBe('{"a":1}')
  })

  it('纯文本模式：原样发送，空文本报错', () => {
    expect(buildUserContent({ ...base, mode: 'text', text: '  ' }, vars).error).toBeTruthy()
    expect(buildUserContent({ ...base, mode: 'text', text: '你好' }, vars).content).toBe('你好')
  })
})
