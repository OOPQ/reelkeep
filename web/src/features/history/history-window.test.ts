import { describe, expect, it } from 'vitest'
import { withinHistoryWindow } from './history-window'

const now = new Date('2026-12-04T12:00:00').getTime()

describe('history window', () => {
  it('keeps entries within seven days', () => {
    expect(withinHistoryWindow('2026-12-04 08:00:00', now)).toBe(true)
    expect(withinHistoryWindow('2026-11-28 08:00:00', now)).toBe(true)
  })

  it('drops older or invalid entries', () => {
    expect(withinHistoryWindow('2026-11-27 11:59:59', now)).toBe(false)
    expect(withinHistoryWindow('', now)).toBe(false)
    expect(withinHistoryWindow('not-a-date', now)).toBe(false)
  })
})
