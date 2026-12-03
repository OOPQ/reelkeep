import type { SortDir, SortKey } from './library-filters'

const STORAGE_KEY = 'pektino.library.view.v1'

export type LibraryViewSnapshot = {
  version?: number
  q: string
  status: string
  source: string
  flag: string
  res: string
  minDur: string
  sortKey: SortKey
  sortDir: SortDir
  tagIds: number[]
  collectionId: number | null
  per: number
}

export const LIBRARY_VIEW_KEYS = [
  'q', 'status', 'source', 'flag', 'res', 'minDur', 'tags', 'collection', 'sort', 'per',
] as const

export function hasLibraryViewParams(search: URLSearchParams): boolean {
  return LIBRARY_VIEW_KEYS.some(key => search.has(key))
}

export function loadLibraryView(): LibraryViewSnapshot | null {
  try {
    const raw = sessionStorage.getItem(STORAGE_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw) as Partial<LibraryViewSnapshot>
    if (typeof parsed !== 'object' || !parsed) return null
    const version = Number(parsed.version) || 1
    let sortKey = (parsed.sortKey || 'first_seen') as SortKey
    let sortDir = (parsed.sortDir || 'desc') as SortDir
    // 旧版本的默认排序是排名升序；一次性迁移到发现时间降序。
    if (version < 2 && sortKey === 'rank' && sortDir === 'asc') {
      sortKey = 'first_seen'
      sortDir = 'desc'
    }
    return {
      version: 2,
      q: typeof parsed.q === 'string' ? parsed.q : '',
      status: typeof parsed.status === 'string' ? parsed.status : 'all',
      source: typeof parsed.source === 'string' ? parsed.source : 'all',
      flag: typeof parsed.flag === 'string' ? parsed.flag : 'none',
      res: typeof parsed.res === 'string' ? parsed.res : 'all',
      minDur: typeof parsed.minDur === 'string' ? parsed.minDur : '',
      sortKey,
      sortDir,
      tagIds: Array.isArray(parsed.tagIds) ? parsed.tagIds.filter(Number.isFinite) : [],
      collectionId: Number(parsed.collectionId) || null,
      per: Number.isFinite(Number(parsed.per)) ? Number(parsed.per) : 50,
    }
  } catch {
    return null
  }
}

export function saveLibraryView(snapshot: LibraryViewSnapshot) {
  try {
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify({ ...snapshot, version: 2 }))
  } catch {
    // 忽略隐私模式/存储配额错误
  }
}
