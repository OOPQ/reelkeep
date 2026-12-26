import { getJSON } from './http'

export function fetchYtdlpVersion() {
  return getJSON<{ version?: string }>('/api/ytdlp')
}

export function fetchToolsStatus<T = unknown>() {
  return getJSON<T>('/api/tools/status')
}

export function fetchTorrentJobs<T = unknown>() {
  return getJSON<T>('/api/torrent/jobs')
}

export function fetchPreviewStatus(token: string) {
  return getJSON<{ ok?: boolean; preview?: { state?: string; version?: string; format?: string } }>(
    `/api/preview/status?token=${encodeURIComponent(token)}`,
  )
}
