import { del, getJSON } from './http'

// 榜单相关响应类型定义在 features/charts/types.ts，这里用泛型透传，避免 lib 反向依赖 feature。

export function fetchCharts<T = unknown>(includeDeleted = false) {
  return getJSON<T>(`/api/charts${includeDeleted ? '?includeDeleted=1' : ''}`)
}

export function fetchPlatforms<T = unknown>(qs: string) {
  return getJSON<T>(`/api/platforms?${qs}`)
}

export function fetchChartLatest<T = unknown>(chartId: string, qs: string) {
  return getJSON<T>(`/api/charts/${encodeURIComponent(chartId)}/latest?${qs}`)
}

export function fetchChartSnapshots<T = unknown>(chartId: string, limit = 50) {
  return getJSON<T>(`/api/charts/${encodeURIComponent(chartId)}/snapshots?limit=${limit}`)
}

export function fetchChartDiff<T = unknown>(chartId: string, from: number, to: number) {
  return getJSON<T>(`/api/charts/${encodeURIComponent(chartId)}/diff?from=${from}&to=${to}`)
}

export function deleteChart(id: string, purge = false) {
  const qs = purge ? '?purge=1' : ''
  return del<unknown>(`/api/charts/${encodeURIComponent(id)}${qs}`)
}
