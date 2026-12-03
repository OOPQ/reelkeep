import * as React from 'react'

export type HotkeyBinding = {
  combo: string
  handler: (event: KeyboardEvent) => void
  /** 默认在输入框/可编辑区域里不触发 */
  allowInInput?: boolean
}

export function isEditableTarget(target: EventTarget | null): boolean {
  return target instanceof Element && Boolean(target.closest('input,textarea,select,[contenteditable]'))
}

export function matchesHotkey(event: KeyboardEvent, combo: string): boolean {
  const parts = combo.toLowerCase().split('+').map(part => part.trim()).filter(Boolean)
  if (!parts.length) return false
  const key = parts[parts.length - 1]
  const wantsMod = parts.some(part => part === 'mod' || part === 'ctrl' || part === 'cmd' || part === 'meta')
  const wantsShift = parts.includes('shift')
  const wantsAlt = parts.includes('alt')
  const hasMod = event.ctrlKey || event.metaKey
  if (wantsMod !== hasMod) return false
  if (wantsAlt !== event.altKey) return false
  // '?' 等符号本身依赖 Shift，不强制要求 shiftKey=false
  const isSymbol = key.length === 1 && !/[a-z0-9]/.test(key)
  if (!isSymbol && wantsShift !== event.shiftKey) return false
  return event.key.toLowerCase() === key
}

export function useHotkeys(bindings: HotkeyBinding[]) {
  const ref = React.useRef(bindings)
  ref.current = bindings

  React.useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      for (const binding of ref.current) {
        if (!matchesHotkey(event, binding.combo)) continue
        if (!binding.allowInInput && isEditableTarget(event.target)) continue
        binding.handler(event)
        break
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])
}
