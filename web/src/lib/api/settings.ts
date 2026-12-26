import { del, getJSON, post } from './http'

export type DesktopInfo = { desktop?: boolean; platform?: string; maximized?: boolean }

export function fetchDesktop() {
  return getJSON<DesktopInfo>('/api/desktop')
}

export function fetchUiPrefs(signal?: AbortSignal) {
  return getJSON<{ prefs?: Record<string, string> }>('/api/ui-prefs', signal)
}

export function saveUiPrefs(prefs: Record<string, string>) {
  return post('/api/ui-prefs', { prefs })
}

export function windowAction(action: 'minimize' | 'maximize' | 'close') {
  return post<{ maximized?: boolean }>('/api/desktop/window', { action })
}

export function fetchUpdateStatus<T = unknown>() {
  return getJSON<T>('/api/update/status')
}

export function checkUpdate<T = unknown>() {
  return getJSON<T>('/api/update')
}

export function fetchBackups<T = unknown>() {
  return getJSON<T>('/api/backups')
}

export function cancelRestore() {
  return del<{ ok: boolean; error?: string }>('/api/backup/restore')
}

export function fetchSources<T = unknown>() {
  return getJSON<T>('/api/sources')
}

export function fetchProjects<T = unknown>() {
  return getJSON<T>('/api/projects')
}
