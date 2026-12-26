import { describe, expect, it } from 'vitest'
import {
  EMPTY_ENTRY_FILTERS,
  entryFacetCount,
  entryFilterCount,
  entryQueryParams,
  visibleEntryStatuses,
} from './chart-entry-filters'
import type { ChartEntryFacets } from './types'

const facets: ChartEntryFacets = {
  total: 10,
  matched: 10,
  visible: 7,
  counts: { new: 2, added: 3, ignored: 3, downloaded: 2 },
}

describe('chart entry filters', () => {
  it('builds query params only from active filters', () => {
    expect(entryQueryParams(EMPTY_ENTRY_FILTERS, 2, 20)).toBe('offset=40&limit=20')
    expect(entryQueryParams({
      ...EMPTY_ENTRY_FILTERS,
      status: 'ignored',
      q: '  hello ',
      rankFrom: '5',
      minScore: '100',
    }, 0, 50)).toBe('offset=0&limit=50&status=ignored&q=hello&rankFrom=5&minScore=100')
  })

  it('counts active filters and facet values', () => {
    expect(entryFilterCount(EMPTY_ENTRY_FILTERS)).toBe(0)
    expect(entryFilterCount({ ...EMPTY_ENTRY_FILTERS, q: 'x', rankTo: '9' })).toBe(2)
    expect(entryFacetCount(facets, 'all')).toBe(7)
    expect(entryFacetCount(facets, 'ignored')).toBe(3)
    expect(entryFacetCount(facets, 'missing')).toBe(0)
    expect(entryFacetCount(undefined, 'new')).toBe(0)
  })

  it('keeps new/ignored and the active status visible, hides empty statuses', () => {
    const values = visibleEntryStatuses(facets, 'all').map(option => option.value)
    expect(values).toContain('new')
    expect(values).toContain('ignored')
    expect(values).toContain('added')
    expect(values).toContain('downloaded')
    expect(values).not.toContain('pending')

    const activeValues = visibleEntryStatuses(facets, 'recycled').map(option => option.value)
    expect(activeValues).toContain('recycled')
  })
})
