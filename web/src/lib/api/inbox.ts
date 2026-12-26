import type { LinkCandidate } from '@/types'
import { del, getJSON } from './http'

export function fetchInbox(opts: { chartId?: string; limit?: number } = {}) {
  const params = new URLSearchParams()
  params.set('limit', String(opts.limit ?? 500))
  if (opts.chartId) params.set('chartId', opts.chartId)
  return getJSON<{ ok: boolean; items: LinkCandidate[]; total: number }>(`/api/inbox?${params.toString()}`)
}

export function fetchInboxChartCounts() {
  return getJSON<{ ok: boolean; counts: Record<string, number> }>('/api/inbox/chart-counts')
}

export function deleteInboxItems(ids: number[]) {
  return del<{ ok: boolean; error?: string }>('/api/inbox/items', { ids })
}
