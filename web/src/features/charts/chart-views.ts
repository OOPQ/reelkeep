import type { ChartInfo } from './types'

export type ChartTab = 'favorites' | 'all' | 'deleted'
export type ChartSnapshotFilter = 'all' | 'ok' | 'failed' | 'never'
export type ChartPendingFilter = 'all' | 'has'
export type ChartKindFilter = 'all' | 'numeric' | 'latest'

export type ChartFilters = {
  q: string
  source: string
  snapshot: ChartSnapshotFilter
  pending: ChartPendingFilter
  kind: ChartKindFilter
}

export const EMPTY_CHART_FILTERS: ChartFilters = {
  q: '',
  source: 'all',
  snapshot: 'all',
  pending: 'all',
  kind: 'all',
}

export function chartTabFromParams(params: URLSearchParams): ChartTab {
  const value = (params.get('tab') || '').toLowerCase()
  if (value === 'all' || value === 'deleted') return value
  // 默认进入“收藏”；旧链接的 favorites=1 也归到这里。
  return 'favorites'
}

export function chartSourceID(info: ChartInfo): string {
  return (info.chart.sourceId || info.chart.provider || '').toLowerCase()
}

export function matchesChartFilters(
  info: ChartInfo,
  filters: ChartFilters,
  pendingByChart: Record<string, number> = {},
  tab: ChartTab = 'all',
): boolean {
  const chart = info.chart
  if (tab === 'deleted') {
    if (!chart.deleted) return false
  } else {
    if (chart.deleted) return false
    if (tab === 'favorites' && !chart.favorite) return false
  }
  if (filters.source !== 'all' && chartSourceID(info) !== filters.source.toLowerCase()) return false
  if (filters.snapshot === 'ok' && info.latest?.status !== 'ok') return false
  if (filters.snapshot === 'failed' && (!info.latest || info.latest.status === 'ok')) return false
  if (filters.snapshot === 'never' && !!info.latest) return false
  if (filters.pending === 'has' && !(pendingByChart[chart.id] > 0)) return false
  if (filters.kind !== 'all' && chart.kind !== filters.kind) return false
  const q = filters.q.trim().toLowerCase()
  if (!q) return true
  const hay = [chart.name, chart.provider, chart.id, chart.sourceId || '']
    .join(' ')
    .toLowerCase()
  return hay.includes(q)
}

export function filterCharts(
  charts: ChartInfo[],
  filters: ChartFilters,
  pendingByChart: Record<string, number> = {},
  tab: ChartTab = 'all',
): ChartInfo[] {
  return charts.filter(info => matchesChartFilters(info, filters, pendingByChart, tab))
}

export function countActiveFilters(filters: ChartFilters): number {
  let n = 0
  if (filters.q.trim()) n++
  if (filters.source !== 'all') n++
  if (filters.snapshot !== 'all') n++
  if (filters.pending !== 'all') n++
  if (filters.kind !== 'all') n++
  return n
}

export function chartFiltersFromParams(params: URLSearchParams): ChartFilters {
  const oneOf = <T extends string>(value: string | null, allowed: readonly T[], fallback: T): T => {
    if (value && (allowed as readonly string[]).includes(value)) return value as T
    return fallback
  }
  return {
    q: params.get('q') || '',
    source: (params.get('source') || 'all').toLowerCase(),
    snapshot: oneOf(params.get('snapshot'), ['all', 'ok', 'failed', 'never'], 'all'),
    pending: oneOf(params.get('pending'), ['all', 'has'], 'all'),
    kind: oneOf(params.get('kind'), ['all', 'numeric', 'latest'], 'all'),
  }
}
