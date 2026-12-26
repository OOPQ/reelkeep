import type { ChartEntryFacets } from './types'

export type ChartEntryFilters = {
  status: string
  q: string
  rankFrom: string
  rankTo: string
  minScore: string
  maxScore: string
}

export const EMPTY_ENTRY_FILTERS: ChartEntryFilters = {
  status: 'all',
  q: '',
  rankFrom: '',
  rankTo: '',
  minScore: '',
  maxScore: '',
}

export type EntryStatusOption = {
  value: string
  label: string
}

// 与后端 chartEntryStatuses 返回的状态一一对应；顺序即胶囊展示顺序。
export const ENTRY_STATUS_OPTIONS: EntryStatusOption[] = [
  { value: 'new', label: '未入库' },
  { value: 'pending', label: '待确认' },
  { value: 'queued', label: '解析中' },
  { value: 'added', label: '已入库' },
  { value: 'downloading', label: '下载中' },
  { value: 'downloaded', label: '已下载' },
  { value: 'download_failed', label: '下载失败' },
  { value: 'failed', label: '上次失败' },
  { value: 'ignored', label: '已忽略' },
  { value: 'recycled', label: '回收站' },
  { value: 'deleted', label: '已删除' },
]

const ALWAYS_VISIBLE = new Set(['new', 'ignored'])

export function entryFilterCount(filters: ChartEntryFilters): number {
  let count = 0
  if (filters.status !== 'all') count++
  if (filters.q.trim()) count++
  if (filters.rankFrom.trim()) count++
  if (filters.rankTo.trim()) count++
  if (filters.minScore.trim()) count++
  if (filters.maxScore.trim()) count++
  return count
}

export function entryQueryParams(filters: ChartEntryFilters, page: number, pageSize: number): string {
  const params = new URLSearchParams({
    offset: String(page * pageSize),
    limit: String(pageSize),
  })
  if (filters.status !== 'all') params.set('status', filters.status)
  const q = filters.q.trim()
  if (q) params.set('q', q)
  for (const key of ['rankFrom', 'rankTo', 'minScore', 'maxScore'] as const) {
    const value = filters[key].trim()
    if (value) params.set(key, value)
  }
  return params.toString()
}

/**
 * 状态胶囊只展示有数字的状态；「未入库 / 已忽略」和当前选中项始终保留，
 * 避免筛到 0 条后无法取消。
 */
export function visibleEntryStatuses(facets: ChartEntryFacets | undefined, active: string): EntryStatusOption[] {
  return ENTRY_STATUS_OPTIONS.filter(option => {
    if (option.value === active) return true
    if (ALWAYS_VISIBLE.has(option.value)) return true
    return (facets?.counts?.[option.value] || 0) > 0
  })
}

export function entryFacetCount(facets: ChartEntryFacets | undefined, status: string): number {
  if (!facets) return 0
  if (status === 'all') return facets.visible
  return facets.counts?.[status] || 0
}
