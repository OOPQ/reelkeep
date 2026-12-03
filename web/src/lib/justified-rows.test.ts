import { describe, expect, it } from 'vitest'
import { buildJustifiedRows, JUSTIFIED_GAP } from './justified-rows'

function item(key: string, aspect: number) {
  return { key, aspect, data: key }
}

describe('buildJustifiedRows', () => {
  it('returns nothing for empty items or zero width', () => {
    expect(buildJustifiedRows([], 1000, 170, 200)).toEqual([])
    expect(buildJustifiedRows([item('a', 16 / 9)], 0, 170, 200)).toEqual([])
  })

  it('keeps every card at or above the minimum width and fits the row', () => {
    const aspects = [16 / 9, 3 / 4, 1, 16 / 9, 3 / 4, 1, 16 / 9, 3 / 4, 1, 16 / 9]
    const width = 800
    const minWidth = 200
    const rows = buildJustifiedRows(aspects.map((a, i) => item(String(i), a)), width, 170, minWidth)

    expect(rows.length).toBeGreaterThan(1)
    for (const row of rows) {
      const total = row.items.reduce((sum, entry) => sum + entry.baseWidth, 0)
        + JUSTIFIED_GAP * (row.items.length - 1)
      expect(total).toBeLessThanOrEqual(width + 0.01)
      for (const entry of row.items) {
        expect(entry.baseWidth).toBeGreaterThanOrEqual(Math.min(minWidth, width) - 0.01)
      }
    }
    expect(rows.at(-1)!.grow).toBe(false)
    expect(rows.slice(0, -1).every(row => row.grow)).toBe(true)
  })

  it('shrinks a single card to a narrow container', () => {
    const rows = buildJustifiedRows([item('wide', 16 / 9)], 120, 210, 230)
    expect(rows).toHaveLength(1)
    expect(rows[0].items[0].baseWidth).toBeLessThanOrEqual(120)
    expect(rows[0].grow).toBe(false)
  })

  it('falls back to a wide aspect for invalid ratios', () => {
    const rows = buildJustifiedRows([item('bad', 0)], 400, 160, 200)
    expect(rows[0].items[0].aspect).toBeCloseTo(16 / 9)
  })
})
