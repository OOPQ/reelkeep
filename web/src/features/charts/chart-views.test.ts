import { describe, expect, it } from 'vitest'
import { chartTabFromParams, countActiveFilters, EMPTY_CHART_FILTERS, filterCharts } from './chart-views'
import type { ChartInfo } from './types'

function info(id: string, opts: { favorite?: boolean; deleted?: boolean; source?: string; enabled?: boolean } = {}): ChartInfo {
  return {
    chart: {
      id,
      name: id,
      provider: opts.source || 'demo',
      sourceId: opts.source || 'demo',
      engine: 'rule',
      kind: 'latest',
      enabled: opts.enabled ?? true,
      favorite: opts.favorite,
      deleted: opts.deleted,
    },
  }
}

const charts = [
  info('fav', { favorite: true }),
  info('normal'),
  info('gone', { deleted: true }),
]

describe('chart tabs', () => {
  it('defaults to favorites and parses all/deleted', () => {
    expect(chartTabFromParams(new URLSearchParams(''))).toBe('favorites')
    expect(chartTabFromParams(new URLSearchParams('tab=all'))).toBe('all')
    expect(chartTabFromParams(new URLSearchParams('tab=deleted'))).toBe('deleted')
    expect(chartTabFromParams(new URLSearchParams('tab=bad'))).toBe('favorites')
  })

  it('filters deleted out of favorites/all and only shows them in deleted', () => {
    expect(filterCharts(charts, EMPTY_CHART_FILTERS, {}, 'favorites').map(c => c.chart.id)).toEqual(['fav'])
    expect(filterCharts(charts, EMPTY_CHART_FILTERS, {}, 'all').map(c => c.chart.id)).toEqual(['fav', 'normal'])
    expect(filterCharts(charts, EMPTY_CHART_FILTERS, {}, 'deleted').map(c => c.chart.id)).toEqual(['gone'])
  })

  it('does not count the tab as an active filter', () => {
    expect(countActiveFilters(EMPTY_CHART_FILTERS)).toBe(0)
  })
})
