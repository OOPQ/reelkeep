import type { ChartInfo } from './types'

export type ChartEnabledFilter = 'all' | 'enabled' | 'disabled'
export type ChartSnapshotFilter = 'all' | 'ok' | 'failed' | 'never'
export type ChartPendingFilter = 'all' | 'has'
export type ChartKindFilter = 'all' | 'numeric' | 'latest'
export type ChartFavoriteFilter = 'all' | 'only'

export type ChartFilters = {
  q: string
  source: string
  favorites: ChartFavoriteFilter
  enabled: ChartEnabledFilter
  snapshot: ChartSnapshotFilter
  pending: ChartPendingFilter
  kind: ChartKindFilter
}

export const EMPTY_CHART_FILTERS: ChartFilters = {
  q: '',
  source: 'all',
  favorites: 'all',
  enabled: 'all',
  snapshot: 'all',
  pending: 'all',
  kind: 'all',
}

export function chartSourceID(info: ChartInfo): string {
  return (info.chart.sourceId || info.chart.provider || '').toLowerCase()
}

export function matchesChartFilters(
  info: ChartInfo,
  filters: ChartFilters,
  pendingByChart: Record<string, number> = {},
): boolean {
  const chart = info.chart
  if (filters.source !== 'all' && chartSourceID(info) !== filters.source.toLowerCase()) return false
  if (filters.favorites === 'only' && !chart.favorite) return false
  if (filters.enabled === 'enabled' && !chart.enabled) return false
  if (filters.enabled === 'disabled' && chart.enabled) return false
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
): ChartInfo[] {
  return charts.filter(info => matchesChartFilters(info, filters, pendingByChart))
}

export function countActiveFilters(filters: ChartFilters): number {
  let n = 0
  if (filters.q.trim()) n++
  if (filters.source !== 'all') n++
  if (filters.favorites !== 'all') n++
  if (filters.enabled !== 'all') n++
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
    favorites: params.get('favorites') === '1' ? 'only' : 'all',
    enabled: oneOf(params.get('enabled'), ['all', 'enabled', 'disabled'], 'all'),
    snapshot: oneOf(params.get('snapshot'), ['all', 'ok', 'failed', 'never'], 'all'),
    pending: oneOf(params.get('pending'), ['all', 'has'], 'all'),
    kind: oneOf(params.get('kind'), ['all', 'numeric', 'latest'], 'all'),
  }
}
