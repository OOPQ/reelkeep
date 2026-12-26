import { describe, expect, it } from 'vitest'
import {
  exactTaxonomyName,
  filterTaxonomy,
  mergeSourceIDs,
  rankTaxonomyChoices,
  taxonomyLibraryPath,
  taxonomyStats,
  type TaxonomyItem,
} from './taxonomy-utils'

const items: TaxonomyItem[] = [
  { id: 1, name: 'Alpha', color: '#111', count: 3, updatedAt: '2026-12-01 10:00:00' },
  { id: 2, name: 'beta', color: '#222', count: 0, updatedAt: '2026-12-03 10:00:00' },
  { id: 3, name: 'Gamma', color: '#333', count: 5, updatedAt: '2026-11-01 10:00:00' },
]

describe('taxonomy utils', () => {
  it('builds library paths', () => {
    expect(taxonomyLibraryPath('collection', 7)).toBe('/?collection=7')
    expect(taxonomyLibraryPath('tag', 8)).toBe('/?tags=8')
  })

  it('filters and searches', () => {
    expect(filterTaxonomy(items, { query: 'mm', filter: 'all', sort: 'updated' }).map(item => item.id)).toEqual([3])
    expect(filterTaxonomy(items, { query: '', filter: 'empty', sort: 'updated' }).map(item => item.id)).toEqual([2])
    expect(filterTaxonomy(items, { query: '', filter: 'used', sort: 'updated' }).map(item => item.id)).toEqual([1, 3])
  })

  it('sorts by updated/name/count', () => {
    expect(filterTaxonomy(items, { query: '', filter: 'all', sort: 'updated' }).map(item => item.id)).toEqual([2, 1, 3])
    expect(filterTaxonomy(items, { query: '', filter: 'all', sort: 'name' }).map(item => item.id)).toEqual([1, 2, 3])
    expect(filterTaxonomy(items, { query: '', filter: 'all', sort: 'count' }).map(item => item.id)).toEqual([3, 1, 2])
  })

  it('summarizes and excludes merge target', () => {
    expect(taxonomyStats(items)).toEqual({ total: 3, used: 2, empty: 1, entries: 8 })
    expect(mergeSourceIDs([1, 2, 3], 2)).toEqual([1, 3])
  })

  it('treats omitted count as zero (Go omitempty)', () => {
    const sparse = [{ id: 4, name: 'sparse', color: '#000', count: undefined as unknown as number }]
    expect(taxonomyStats(sparse)).toEqual({ total: 1, used: 0, empty: 1, entries: 0 })
    expect(filterTaxonomy(sparse, { query: '', filter: 'empty', sort: 'updated' })).toHaveLength(1)
  })

  it('ranks choices by has, usage and recent use', () => {
    const choices = [
      { id: 1, name: '常用', color: '#111', count: 9, lastUsedAt: '2026-12-01 10:00:00', has: false },
      { id: 2, name: '最近', color: '#222', count: 1, lastUsedAt: '2026-12-05 10:00:00', has: true },
      { id: 3, name: '偶用', color: '#333', count: 2, lastUsedAt: '2026-12-04 10:00:00', has: false },
    ]
    expect(rankTaxonomyChoices(choices, '').map(item => item.id)).toEqual([2, 1, 3])
    expect(rankTaxonomyChoices(choices, '常').map(item => item.id)).toEqual([1])
    expect(exactTaxonomyName(choices, '  最近 ')?.id).toBe(2)
    expect(exactTaxonomyName(choices, '不存在')).toBeUndefined()
  })
})
