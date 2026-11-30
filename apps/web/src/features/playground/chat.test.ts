import { describe, expect, it } from 'vitest'
import { type InputValues, buildUserContent, checkSourceUrl, mediaPart } from './chat'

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

describe('mediaPart', () => {
  const a = (mime: string, sourceUrl = '') => ({ id: '1', name: 'f', mime, size: 1, dataUrl: `data:${mime};base64,QUJD`, sourceUrl })

  it('按类型生成片段，并把原始地址写入 x_source_url', () => {
    expect(mediaPart(a('image/png', ' https://x/a.png '), 'chat_completions')).toEqual({ type: 'image_url', image_url: { url: 'data:image/png;base64,QUJD' }, x_source_url: 'https://x/a.png' })
    expect(mediaPart(a('image/png'), 'responses')).toEqual({ type: 'input_image', image_url: 'data:image/png;base64,QUJD' })
    expect(mediaPart(a('audio/mpeg'), 'chat_completions')).toEqual({ type: 'input_audio', input_audio: { data: 'QUJD', format: 'mp3' } })
    expect(mediaPart(a('video/mp4'), 'chat_completions')).toEqual({ type: 'video_url', video_url: { url: 'data:video/mp4;base64,QUJD' } })
    expect(mediaPart(a('application/pdf', 'https://x/a.pdf'), 'chat_completions')).toEqual({ type: 'file', file: { filename: 'f', file_data: 'data:application/pdf;base64,QUJD' }, x_source_url: 'https://x/a.pdf' })
    expect(mediaPart(a('application/pdf'), 'responses')).toMatchObject({ type: 'input_file', filename: 'f' })
  })

  it('原始地址必须是 http(s)', () => {
    expect(checkSourceUrl(a('image/png', 'ftp://x'))).not.toBe('')
    expect(checkSourceUrl(a('image/png', 'https://x/a.png'))).toBe('')
    expect(checkSourceUrl(a('image/png'))).toBe('')
  })
})
