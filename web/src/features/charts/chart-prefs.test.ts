import { beforeEach, describe, expect, it, vi } from 'vitest'
import { loadChartPrefs, saveChartPrefs } from './chart-prefs'

const memory = new Map<string, string>()

beforeEach(() => {
  memory.clear()
  vi.stubGlobal('localStorage', {
    getItem: (key: string) => memory.get(key) ?? null,
    setItem: (key: string, value: string) => { memory.set(key, value) },
    removeItem: (key: string) => { memory.delete(key) },
  })
})

describe('chart prefs', () => {
  it('round-trips per-chart preferences', () => {
    saveChartPrefs('chart-a', {
      range: '2,3', entryFilter: 'ignored', pageSize: 50, incremental: true,
      entryQuery: 'abc', rankFrom: '10', rankTo: '20', minScore: '100', maxScore: '900',
    })
    expect(loadChartPrefs('chart-a')).toEqual({
      range: '2,3', entryFilter: 'ignored', pageSize: 50, incremental: true,
      entryQuery: 'abc', rankFrom: '10', rankTo: '20', minScore: '100', maxScore: '900',
    })
    expect(loadChartPrefs('chart-b')).toBeNull()
  })

  it('falls back safely for damaged values', () => {
    memory.set('pektino.chart.prefs.v1', JSON.stringify({ bad: { pageSize: 999 } }))
    expect(loadChartPrefs('bad')).toEqual({
      range: '50', entryFilter: 'all', pageSize: 20, incremental: false,
      entryQuery: '', rankFrom: '', rankTo: '', minScore: '', maxScore: '',
    })
  })
})
