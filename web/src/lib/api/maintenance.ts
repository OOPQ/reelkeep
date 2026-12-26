import type { DedupeResponse } from '@/types'
import { getJSON, post } from './http'

// ---- 压缩转码 ----

export function getTranscodePresets<T = unknown>() {
  return getJSON<T>('/api/maintenance/transcode/presets')
}

export function getTranscodeCandidates<T = unknown>(opts: { page: number; query: string; includeCompressed: boolean }) {
  const qs = new URLSearchParams({
    offset: String(opts.page * 50),
    limit: '50',
    q: opts.query,
    includeCompressed: opts.includeCompressed ? '1' : '0',
  })
  return getJSON<T>(`/api/maintenance/transcode/candidates?${qs.toString()}`)
}

export function getTranscodeStatus<T = unknown>() {
  return getJSON<T>('/api/maintenance/transcode/status')
}

export function getTranscodeJobs<T = unknown>(opts: { page: number; state: string }) {
  const qs = new URLSearchParams({
    offset: String(opts.page * 20),
    limit: '20',
    state: opts.state,
  })
  return getJSON<T>(`/api/maintenance/transcode/jobs?${qs.toString()}`)
}

export function estimateTranscode<T = unknown>(tokens: string[], preset: string) {
  return post<T>('/api/maintenance/transcode/estimate', { tokens, preset })
}

// ---- 维护 / 体检 / 查重 ----

export function fetchInvalidFiles<T = unknown>() {
  return getJSON<T>('/api/invalid-files')
}

export function fetchAudit<T = unknown>() {
  return getJSON<T>('/api/maintenance/audit')
}

export function fetchDedupe() {
  return getJSON<DedupeResponse>('/api/dedupe')
}

export function fetchDedupeIgnored<T = unknown>() {
  return getJSON<T>('/api/dedupe/ignored')
}
