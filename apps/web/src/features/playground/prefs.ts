import type { PlaygroundInputMode } from '@/api/types'
import type { Protocol } from './chat'

/** 上次的选择；只保存 ID/开关，绝不包含明文 API Key、变量值与 biz_id。 */
export type PlaygroundPrefs = {
  keyId: string
  scene: string
  mode: PlaygroundInputMode
  protocol: Protocol
  stream: boolean
  debug: boolean
  onlyKeyScenes: boolean
}

export const DEFAULT_PREFS: PlaygroundPrefs = { keyId: '', scene: '', mode: 'form', protocol: 'chat_completions', stream: true, debug: false, onlyKeyScenes: false }

// Key 与场景属于工作空间，按工作空间分别保存
const storageKey = (ws: number | null) => `playground:prefs:${ws ?? 0}`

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
