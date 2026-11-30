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
  enabled: boolean
  favorite?: boolean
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

export type LatestResponse = { ok: boolean; snapshot: Snapshot | null; total?: number }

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
