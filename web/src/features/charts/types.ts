export type Chart = {
  id: string
  name: string
  provider: string
  engine: string
  kind: string
  period?: string
  sourceId?: string
  chartKey?: string
  origin?: string
  autoMode?: 'off' | 'inbox' | 'download'
  enabled: boolean
  favorite?: boolean
  deleted?: boolean
}

export type ChartProbeEntry = {
  rank: number
  title?: string
  token: string
  pageUrl?: string
  coverUrl?: string
}

export type ChartProbeResult = {
  ok: boolean
  entries?: ChartProbeEntry[]
  total?: number
  error?: string
}

export type ChartEntry = {
  rank: number
  token: string
  title?: string
  pageUrl?: string
  coverUrl?: string
  score?: number
}

export type Snapshot = {
  id: number
  chartId: string
  capturedAt: string
  status: string
  total: number
  error?: string
  entries?: ChartEntry[]
}

export type ChartInfo = { chart: Chart; latest?: Snapshot; providers?: string[]; sourceLabel?: string; pageUrl?: string }

export type ChartEntryFacets = {
  total: number
  matched: number
  visible: number
  counts: Record<string, number>
}

export type LatestResponse = {
  ok: boolean
  snapshot: Snapshot | null
  total?: number
  snapshotTotal?: number
  statuses?: Record<string, string>
  facets?: ChartEntryFacets
}

export type PlatformInfo = {
  id: string
  name: string
  aliases?: string[]
  engine: string
  description?: string
  auth?: string
  capabilities?: string[]
  defaultCharts?: Array<{ id: string; name: string; kind: string; url: string; period?: string }>
  mode: 'chart' | 'link'
  installed: boolean
  configured: boolean
  chartCount: number
  featured?: boolean
}
