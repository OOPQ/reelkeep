import { describe, expect, it } from 'vitest'
import { matchesHotkey } from './hotkeys'

const event = (patch: Partial<KeyboardEvent>) => ({
  key: '',
  ctrlKey: false,
  metaKey: false,
  shiftKey: false,
  altKey: false,
  ...patch,
} as KeyboardEvent)

describe('hotkeys', () => {
  it('matches mod+k with ctrl or meta', () => {
    expect(matchesHotkey(event({ key: 'k', ctrlKey: true }), 'mod+k')).toBe(true)
    expect(matchesHotkey(event({ key: 'K', metaKey: true }), 'mod+k')).toBe(true)
    expect(matchesHotkey(event({ key: 'k' }), 'mod+k')).toBe(false)
  })

  it('does not fire a plain key when a modifier is held', () => {
    expect(matchesHotkey(event({ key: 'r' }), 'r')).toBe(true)
    expect(matchesHotkey(event({ key: 'r', ctrlKey: true }), 'r')).toBe(false)
    expect(matchesHotkey(event({ key: 'r', shiftKey: true }), 'r')).toBe(false)
  })

  it('allows symbol keys such as ? with shift', () => {
    expect(matchesHotkey(event({ key: '?', shiftKey: true }), '?')).toBe(true)
    expect(matchesHotkey(event({ key: '/' }), '/')).toBe(true)
  })
})
