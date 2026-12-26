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
  lastUsedAt?: string
}

export type TaxonomyChoice = {
  id: number
  name: string
  color: string
  count?: number
  lastUsedAt?: string
  updatedAt?: string
  has?: boolean
}

/** 浮窗/选择器里的分类排序：已选 > 使用次数 > 最近使用 > 名称。 */
export function rankTaxonomyChoices<T extends TaxonomyChoice>(items: T[], query: string): T[] {
  const needle = query.trim().toLowerCase()
  return items
    .filter(item => !needle || item.name.toLowerCase().includes(needle))
    .sort((a, b) => {
      if (!!a.has !== !!b.has) return a.has ? -1 : 1
      const byCount = (Number(b.count) || 0) - (Number(a.count) || 0)
      if (byCount) return byCount
      const byUsed = (b.lastUsedAt || b.updatedAt || '').localeCompare(a.lastUsedAt || a.updatedAt || '')
      if (byUsed) return byUsed
      return a.name.localeCompare(b.name, 'zh-CN')
    })
}

export function exactTaxonomyName<T extends TaxonomyChoice>(items: T[], name: string): T | undefined {
  const needle = name.trim().toLowerCase()
  if (!needle) return undefined
  return items.find(item => item.name.trim().toLowerCase() === needle)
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
