import type { PlaygroundInputMode } from '@/api/types'
import type { Protocol } from './chat'

/** 某个场景下上次填写的内容：所选版本与三种输入模式各自的值 */
export type SceneDraft = { versionNo: string; form: Record<string, string>; json: string; text: string }

/** 上次的选择与按场景记住的输入内容；绝不包含明文虚拟密钥。 */
export type PlaygroundPrefs = {
  keyId: string
  scene: string
  mode: PlaygroundInputMode
  protocol: Protocol
  stream: boolean
  debug: boolean
  onlyKeyScenes: boolean
  bizId: string
  /** 按 sceneCode 保存的草稿 */
  drafts: Record<string, SceneDraft>
}

export const DEFAULT_PREFS: PlaygroundPrefs = { keyId: '', scene: '', mode: 'form', protocol: 'chat_completions', stream: true, debug: false, onlyKeyScenes: false, bizId: '', drafts: {} }

// Key 与场景属于工作空间，按工作空间分别保存
const storageKey = (ws: number | null) => `playground:prefs:${ws ?? 0}`

const MAX_DRAFTS = 50 // 只保留最近用过的场景，避免无限增长

function parseDrafts(raw: unknown): Record<string, SceneDraft> {
  const out: Record<string, SceneDraft> = {}
  if (!raw || typeof raw !== 'object') return out
  for (const [k, v] of Object.entries(raw as Record<string, Partial<SceneDraft>>)) {
    if (!v || typeof v !== 'object') continue
    const form: Record<string, string> = {}
    for (const [n, val] of Object.entries(v.form ?? {})) if (typeof val === 'string') form[n] = val
    out[k] = { versionNo: typeof v.versionNo === 'string' ? v.versionNo : '', form, json: typeof v.json === 'string' ? v.json : '{}', text: typeof v.text === 'string' ? v.text : '' }
  }
  return out
}

/** 写入某场景的草稿并放到末尾（对象键序即最近使用序），超出上限时丢弃最旧的 */
export function putDraft(drafts: Record<string, SceneDraft>, scene: string, d: SceneDraft): Record<string, SceneDraft> {
  const { [scene]: _old, ...rest } = drafts
  return Object.fromEntries(Object.entries({ ...rest, [scene]: d }).slice(-MAX_DRAFTS))
}

export function loadPrefs(ws: number | null): PlaygroundPrefs {
  try {
    const raw = localStorage.getItem(storageKey(ws))
    if (!raw) return DEFAULT_PREFS
    const p = JSON.parse(raw) as Partial<PlaygroundPrefs>
    return {
      keyId: typeof p.keyId === 'string' ? p.keyId : '',
      scene: typeof p.scene === 'string' ? p.scene : '',
      mode: p.mode === 'json' || p.mode === 'text' ? p.mode : 'form',
      protocol: p.protocol === 'responses' ? 'responses' : 'chat_completions',
      stream: typeof p.stream === 'boolean' ? p.stream : true,
      debug: p.debug === true,
      onlyKeyScenes: p.onlyKeyScenes === true,
      bizId: typeof p.bizId === 'string' ? p.bizId : '',
      drafts: parseDrafts(p.drafts),
    }
  } catch {
    return DEFAULT_PREFS
  }
}

export function savePrefs(ws: number | null, p: PlaygroundPrefs) {
  try {
    localStorage.setItem(storageKey(ws), JSON.stringify(p))
  } catch {
    // 隐私模式/配额已满：忽略，仅失去记忆功能
  }
}
