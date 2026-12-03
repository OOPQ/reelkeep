export type ChartPrefs = {
  range: string
  entryFilter: string
  pageSize: number
  incremental: boolean
}

const STORAGE_KEY = 'pektino.chart.prefs.v1'

export function loadChartPrefs(chartID: string): ChartPrefs | null {
  if (!chartID) return null
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return null
    const all = JSON.parse(raw) as Record<string, Partial<ChartPrefs>>
    const item = all[chartID]
    if (!item || typeof item !== 'object') return null
    return {
      range: typeof item.range === 'string' && item.range ? item.range : '50',
      entryFilter: typeof item.entryFilter === 'string' && item.entryFilter ? item.entryFilter : 'all',
      pageSize: [20, 50, 100].includes(Number(item.pageSize)) ? Number(item.pageSize) : 20,
      incremental: item.incremental === true,
    }
  } catch {
    return null
  }
}

export function saveChartPrefs(chartID: string, prefs: ChartPrefs) {
  if (!chartID) return
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    const all = raw ? JSON.parse(raw) as Record<string, ChartPrefs> : {}
    all[chartID] = prefs
    localStorage.setItem(STORAGE_KEY, JSON.stringify(all))
  } catch {
    // 忽略隐私模式/配额错误
  }
}
