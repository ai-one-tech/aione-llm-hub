/** 复制文本；非安全上下文（http）下 navigator.clipboard 不可用，回退到 execCommand。 */
export async function copyText(text: string): Promise<boolean> {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      // 回退
    }
  }
  // 回退：textarea 必须挂在当前弹层（Radix Dialog/Sheet）内部，否则焦点陷阱会抢走焦点，execCommand 静默失败
  const host = (document.activeElement as HTMLElement | null)?.closest<HTMLElement>('[role="dialog"]') ?? document.body
  const prev = document.activeElement as HTMLElement | null
  const ta = document.createElement('textarea')
  ta.value = text
  ta.setAttribute('readonly', '')
  ta.style.cssText = 'position:fixed;top:0;left:0;width:1px;height:1px;opacity:0;pointer-events:none'
  host.appendChild(ta)
  ta.focus({ preventScroll: true })
  ta.select()
  ta.setSelectionRange(0, text.length)
  try {
    return document.execCommand('copy')
  } catch {
    return false
  } finally {
    host.removeChild(ta)
    prev?.focus?.({ preventScroll: true })
  }
}
