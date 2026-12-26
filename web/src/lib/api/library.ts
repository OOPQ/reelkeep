import type { Row } from '@/types'
import { getJSON } from './http'

export type TagItem = {
  id: number
  name: string
  color: string
  has: boolean
  count?: number
  lastUsedAt?: string
}

export type CollectionItem = {
  id: number
  name: string
  color: string
  has: boolean
  count?: number
  lastUsedAt?: string
}

// 媒体库列表：查询串由调用方（use-library-rows）统一拼接。
export function fetchRows(qs: string) {
  return getJSON<{ ok: boolean; rows: Row[]; total: number }>(`/api/rows?${qs}`)
}

// 当前筛选下的全部 token（预览浮窗上下翻页用）。
export function fetchRowTokens(qs: string) {
  return getJSON<{ ok: boolean; tokens: string[]; total: number }>(`/api/rows/tokens?${qs}`)
}

export function fetchTags<T = { items: TagItem[] }>(token?: string | null) {
  const qs = token ? `?token=${encodeURIComponent(token)}` : ''
  return getJSON<T>(`/api/tags${qs}`)
}

export function fetchCollections<T = { items: CollectionItem[] }>(token?: string | null) {
  const qs = token ? `?token=${encodeURIComponent(token)}` : ''
  return getJSON<T>(`/api/collections${qs}`)
}

export function fetchCollectionTokens(id: number | null) {
  return getJSON<{ tokens: string[] }>(`/api/collections/items?id=${id}`)
}

export function fetchSnapshots<T = unknown>(token: string | null) {
  return getJSON<T>(`/api/snapshots?token=${encodeURIComponent(token || '')}`)
}

export function fetchSnapshotJobs<T = unknown>(token: string | null) {
  return getJSON<T>(`/api/snapshot/jobs?token=${encodeURIComponent(token || '')}`)
}
