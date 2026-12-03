export type TaxonomyKind = 'collection' | 'tag'
export type TaxonomyFilter = 'all' | 'used' | 'empty'
export type TaxonomySort = 'updated' | 'name' | 'count'

export type TaxonomyItem = {
  id: number
  name: string
  color: string
  count: number
  coverToken?: string
  createdAt?: string
  updatedAt?: string
}

export type TaxonomyView = {
  query: string
  filter: TaxonomyFilter
  sort: TaxonomySort
}

export function taxonomyLibraryPath(kind: TaxonomyKind, id: number): string {
  return kind === 'collection' ? `/?collection=${id}` : `/?tags=${id}`
}

export function filterTaxonomy(items: TaxonomyItem[], view: TaxonomyView): TaxonomyItem[] {
  const needle = view.query.trim().toLowerCase()
  return items
    .filter(item => {
      const count = Number(item.count) || 0
      if (needle && !item.name.toLowerCase().includes(needle)) return false
      if (view.filter === 'used') return count > 0
      if (view.filter === 'empty') return count === 0
      return true
    })
    .sort((a, b) => {
      if (view.sort === 'name') return a.name.localeCompare(b.name, 'zh-CN')
      if (view.sort === 'count') return (Number(b.count) || 0) - (Number(a.count) || 0) || a.name.localeCompare(b.name, 'zh-CN')
      return (b.updatedAt || b.createdAt || '').localeCompare(a.updatedAt || a.createdAt || '') || a.id - b.id
    })
}

export function taxonomyStats(items: TaxonomyItem[]) {
  return {
    total: items.length,
    used: items.filter(item => (Number(item.count) || 0) > 0).length,
    empty: items.filter(item => (Number(item.count) || 0) === 0).length,
    entries: items.reduce((sum, item) => sum + (Number(item.count) || 0), 0),
  }
}

export function mergeSourceIDs(ids: number[], targetID: number): number[] {
  return ids.filter(id => id !== targetID)
}
