export type DownloadItem = {
  token: string
  title?: string
  state: string
  bytes: number
  total?: number
  expected?: number
  speed?: number
  error?: string
  history?: boolean
  addedAt?: string
  source?: string
  engine?: string
  mode?: string
  phase?: string
  quality?: string
}

export type CoverRef = {
  uid?: string
  state: 'ready' | 'queued' | 'fetching' | 'retry' | 'failed' | 'unavailable' | string
  version?: string
  url?: string
  error?: string
}

export type PreviewRef = {
  uid?: string
  state: 'idle' | 'queued' | 'fetching' | 'ready' | 'retry' | 'failed' | 'unavailable' | string
  format?: 'mp4' | 'gif'
  version?: string
  error?: string
}

export type Row = {
  token: string
  status: string
  cover?: CoverRef
  preview?: PreviewRef
  tags?: Array<{ id: number; name: string; color: string }>
  fav: string
  rank: string
  page: string
  duration: string
  seconds: string
  res: string
  views: string
  likes: string
  uploaded: string
  url: string
  page_url: string
  site: string
  source: string
  source_id: string
  engine?: string
  origin?: string
  title: string
  cover_url: string
  download_kind: string
  download_headers: string
  extra: string
  first_seen: string
  last_seen: string
  sent_at: string
  note: string
  file_name: string
  file_path: string
  file_size: string
  file_date: string
  file_added_at?: string
  play_count: string
  last_play: string
  rating: string
  recycled_at?: string
  recycled_from?: string
}

export type Stats = {
  total: number
  new: number
  done: number
  recycled: number
  failed: number
  hours: number
  todayAdded: number
  todayHours: number
  byRes?: Record<string, number>
  busy?: boolean
  downloaded: number
  missing: number
  favorites: number
  watched: number
  toWatch: number
  diskGB: number
  contentDir: string
  fileCount: number
  coverMissing?: number
  ledgerPath?: string
  lastSeen?: string
}

export type Source = {
  key: string
  name: string
  origin?: 'builtin'
  enabled?: boolean
  pageSize?: number
  capabilities?: string[]
  ranks?: Array<{ key: string; label: string; group?: string }>
}

// SourceCatalogItem 是 /api/state.sourceCatalog 的条目：只描述来源身份和元数据。
export type SourceCatalogItem = {
  key: string
  label: string
  kind: 'builtin' | 'provider' | 'internal' | string
  enabled: boolean
  capabilities?: string[]
  ranks?: Array<{ key: string; label: string; group?: string }>
  aliases?: string[]
}

export type MediaConfig = {
  base: string
  key: string
}

export type AppSettings = {
  proxy?: string
  proxyMode?: 'system' | 'none' | 'manual' | string
  concurrent?: number
  ffmpegPath?: string
  ytDlpPath?: string
  ytDlpCookies?: string
  ytDlpJsRuntime?: string
  ytDlpImpersonate?: string
  ytDlpCookiesFromBrowser?: string
  ytDlpQuality?: string
  ytDlpSubtitles?: boolean
  ytDlpSubtitleLangs?: string
  retryCount?: number
  retryDelay?: number
  torrentLimitKB?: number
  httpLimitKB?: number
  httpConnections?: number
  perSourceConcurrent?: number
  playerVolume?: number
  playerMuted?: boolean
  playerPlayMode?: string
  czkawkaPath?: string
  dedupeKeepPolicy?: string
  dedupeProtectedDirs?: string[]
  dedupeReferenceOnly?: boolean
  ytDlpHandoff?: boolean
  torrentBackend?: string
  qbtUrl?: string
  qbtUser?: string
  qbtPass?: string
}

export type Snapshot = {
  isCover?: boolean
  name: string
  time: number
  createdAt: string
  url: string
}

export type JobProgress = {
  phase?: string
  done?: number
  total?: number
  elapsed?: number
  speed?: number
  eta?: number
  at?: string
  added?: number
  updated?: number
  staged?: number
  count?: number
  failed?: number
  kind?: string
  error?: string
  finishedAt?: number
  addedTokens?: string[]
}

export type Job = {
  running?: boolean
  elapsed?: number
  rank?: string
  progress?: JobProgress | null
}

export type DedupeItem = {
  row: Row
  size: number
  width: number
  height: number
  duration: number
  bitrate: number
  codec: string
  fps: number
  suggested: boolean
  protected?: boolean
}

export type DedupeGroup = {
  id: string
  signature: string
  kinds: string[]
  confidence: 'exact' | 'high' | 'review'
  reasons: string[]
  suggestedToken: string
  items: DedupeItem[]
}

export type LinkCandidate = {
  id: number
  kind?: 'link' | 'chart' | 'list' | 'url'
  batchId: string
  batchName?: string
  url: string
  source: string
  sourceId?: string
  engine?: string
  origin?: string
  chartId?: string
  chartKey?: string
  rank?: string
  title?: string
  pageUrl?: string
  mediaUrl?: string
  coverUrl?: string
  duration?: string
  seconds?: string
  token?: string
  uid?: string
  cover?: CoverRef
  size?: number
  contentType?: string
  mode?: string
  online: boolean
  range: boolean
  probeError?: string
  error?: string
  status: 'pending' | 'queued' | 'added' | 'ignored' | 'failed'
  downloadState?: 'none' | 'queued' | 'downloading' | 'done' | 'failed'
  fileState?: 'none' | 'present' | 'missing'
  hasRow?: boolean
  createdAt: string
  updatedAt: string
}

export type HealthIssue = {
  token: string
  title: string
  source: string
  filePath: string
  fileName: string
  issue: 'missing' | 'unreadable' | 'zero' | 'extension' | 'size_mismatch' | 'unplayable' | 'broken' | 'bad_extension'
  detail: string
  dbSize: number
  actualSize: number
}

export type HealthOrphan = {
  path: string
  name: string
  size: number
  date: string
}

export type HealthReport = {
  scannedAt: string
  deep: boolean
  checked: number
  issues: HealthIssue[]
  orphans: HealthOrphan[]
  warnings: string[]
}

export type DedupeResponse = {
  ok: boolean
  engine: { path: string; version: string; available: boolean; error: string }
  job: null | {
    running: boolean
    phase: string
    startedAt: string
    finishedAt: string
    error: string
    warnings: string[] | null
  }
  lastScan: string
  keepPolicy: string
  referenceOnly: boolean
  protectedDirs: string[]
  warnings?: string[]
  groups: DedupeGroup[]
  stats: { groups: number; items: number; exact: number; high: number; review: number }
}

export type AppState = {
  ok: boolean
  api: number
  rev: number
  rowsRev: number
  coverRev?: number
  previewRev?: number
  stats: Stats
  sources: Source[]
  sourceCatalog?: SourceCatalogItem[]
  media: MediaConfig
  coverBase?: string
  coverQueue?: { pending?: number; failed?: number }
  chartJob?: {
    chartId?: string
    chartName?: string
    phase?: string
    running?: boolean
    done?: number
    total?: number
    coversDone?: number
    coversTotal?: number
    coversFailed?: number
    startedAt?: string
    finishedAt?: string
    error?: string
  }
  settings: AppSettings
  rows?: Row[]
  download?: {
    running?: boolean
    paused?: boolean
    phase?: string
    total?: number
    done?: number
    failed?: number
    queued?: number
    pausedCount?: number
    bytes?: number
    speed?: number
    pid?: number
    active?: string[]
    errors?: Array<{ token?: string; error?: string }>
    items?: DownloadItem[]
  }
  job?: Job
  log?: unknown
  project?: unknown
  resume?: unknown
  metrics?: unknown
}
