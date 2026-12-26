import * as React from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { BarChart3, Download, ExternalLink, History, Inbox, MoreHorizontal, RefreshCw, RotateCcw, Settings2 } from 'lucide-react'
import { toast } from 'sonner'
import { post } from '@/lib/api'
import { useAppState } from '@/features/use-app-state'
import { confirmAction } from '@/store/confirm'
import { cn } from '@/lib/utils'
import { sourceLabelMap } from '@/lib/source-catalog'
import { useResizableColumns } from '@/lib/resizable-columns'
import { parseScrapeRange } from '@/features/acquire/scrape-range'
import { loadChartPrefs, saveChartPrefs } from './chart-prefs'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { ApiError } from '@/components/api-error'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Page, PageBody, PageHeader, PageToolbar } from '@/components/layout/page'
import { ChartAddDialog } from './chart-add-dialog'
import { ChartEntries } from './chart-entries'
import { ChartEntryDetailDialog } from './chart-entry-detail'
import { ChartFilters as ChartFiltersBar } from './chart-filters'
import { ChartHistoryDialog } from './chart-history-dialog'
import { ChartInboxDialog } from './chart-inbox-dialog'
import { ChartList } from './chart-list'
import { ChartMaintainDialog } from './chart-maintain-dialog'
import { kindLabel, inferChartSource } from './chart-utils'
import {
  EMPTY_ENTRY_FILTERS,
  entryQueryParams,
  type ChartEntryFilters,
} from './chart-entry-filters'
import {
  EMPTY_CHART_FILTERS,
  chartFiltersFromParams,
  chartSourceID,
  chartTabFromParams,
  countActiveFilters,
  filterCharts,
  type ChartFilters,
  type ChartTab,
} from './chart-views'
import type { Chart, ChartEntry, ChartInfo, ChartProbeResult, LatestResponse, PlatformInfo, Snapshot } from './types'

const CHART_COLUMNS_KEY = 'pektino.chart.columns.v1'
const CHART_COLUMN_DEFAULTS = { rank: 40, cover: 216, token: 150, score: 72, status: 82, actions: 76 }
const CHART_COLUMN_MINS = { rank: 32, cover: 96, token: 80, score: 56, status: 66, actions: 60 }
const CHART_COLUMN_MAXS = { rank: 80, cover: 480, token: 360, score: 160, status: 180, actions: 140 }

async function fetchJSON<T>(path: string): Promise<T> {
  const res = await fetch(path, { cache: 'no-store' })
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return res.json() as Promise<T>
}

export function ChartsPage({ embedded = false }: { embedded?: boolean }) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()
  const [pageSize, setPageSize] = React.useState(20)
  const [fetchRange, setFetchRange] = React.useState('50')
  const [incremental, setIncremental] = React.useState(false)
  const fetchSpec = parseScrapeRange(fetchRange)
  const fetchRangeValid = Boolean(fetchSpec && (fetchSpec.skip + fetchSpec.limit) <= 500)
  const [page, setPage] = React.useState(0)
  const [entryFilters, setEntryFilters] = React.useState<ChartEntryFilters>(EMPTY_ENTRY_FILTERS)
  const [appliedQuery, setAppliedQuery] = React.useState('')
  // 输入框保留即时反馈，查询用 250ms 防抖后的关键词，避免每个按键都打服务端。
  React.useEffect(() => {
    const timer = window.setTimeout(() => setAppliedQuery(entryFilters.q.trim()), 250)
    return () => window.clearTimeout(timer)
  }, [entryFilters.q])
  const entryQuerySpec = React.useMemo(
    () => ({ ...entryFilters, q: appliedQuery }),
    [entryFilters, appliedQuery],
  )
  const [selected, setSelected] = React.useState(searchParams.get('chart') || '')
  const [busy, setBusy] = React.useState('')
  const [importing, setImporting] = React.useState(false)
  const [ingesting, setIngesting] = React.useState(false)
  const [customOpen, setCustomOpen] = React.useState(false)
  const [addMode, setAddMode] = React.useState<'platform' | 'custom'>('platform')
  const [custom, setCustom] = React.useState({ name: '', provider: 'auto', period: 'all', url: '' })
  const [probe, setProbe] = React.useState<{ key: string; result: ChartProbeResult } | null>(null)
  const [probing, setProbing] = React.useState(false)
  const [maintainOpen, setMaintainOpen] = React.useState(false)
  const [renameValue, setRenameValue] = React.useState('')
  const [autoMode, setAutoMode] = React.useState<'off' | 'inbox' | 'download'>('off')
  const [catalogQuery, setCatalogQuery] = React.useState('')
  const [platformBusy, setPlatformBusy] = React.useState('')
  const [platformLimit, setPlatformLimit] = React.useState(50)
  const [inboxOpen, setInboxOpen] = React.useState(false)
  const [historyOpen, setHistoryOpen] = React.useState(false)
  const [detailEntry, setDetailEntry] = React.useState<ChartEntry | null>(null)
  const [filters, setFilters] = React.useState<ChartFilters>(() => chartFiltersFromParams(searchParams))
  const [tab, setTab] = React.useState<ChartTab>(() => chartTabFromParams(searchParams))
  const [favoriteBusy, setFavoriteBusy] = React.useState('')
  const chartColumns = useResizableColumns(CHART_COLUMNS_KEY, CHART_COLUMN_DEFAULTS, {
    min: CHART_COLUMN_MINS,
    max: CHART_COLUMN_MAXS,
  })
  const { data: appState } = useAppState()

  const chartsQuery = useQuery<{ ok: boolean; charts: ChartInfo[] }>({
    queryKey: ['charts'],
    queryFn: () => fetchJSON('/api/charts?includeDeleted=1'),
    refetchInterval: 30000,
  })
  const platforms = useQuery<{ ok: boolean; platforms: PlatformInfo[]; total: number }>({
    queryKey: ['platforms', catalogQuery, platformLimit],
    queryFn: () =>
      fetchJSON(`/api/platforms?q=${encodeURIComponent(catalogQuery)}&mode=chart&offset=0&limit=${platformLimit}`),
    enabled: customOpen,
  })
  const inboxCounts = useQuery<{ ok: boolean; counts: Record<string, number> }>({
    queryKey: ['inbox-counts'],
    queryFn: () => fetchJSON('/api/inbox/chart-counts'),
    refetchInterval: 30000,
  })
  const charts = chartsQuery.data?.charts || []
  const pendingByChart = inboxCounts.data?.counts || {}
  const catalogLabels = React.useMemo(
    () => sourceLabelMap(appState?.sourceCatalog || []),
    [appState?.sourceCatalog],
  )
  const visibleForTab = React.useMemo(
    () => charts.filter(info => tab === 'deleted' ? !!info.chart.deleted : !info.chart.deleted),
    [charts, tab],
  )
  const allCount = React.useMemo(() => charts.filter(info => !info.chart.deleted).length, [charts])
  const favoriteCount = React.useMemo(
    () => charts.filter(info => !info.chart.deleted && info.chart.favorite).length,
    [charts],
  )
  const deletedCount = React.useMemo(() => charts.filter(info => !!info.chart.deleted).length, [charts])

  // 来源筛选只列出当前标签里有榜单的来源；数量就是榜单数，标签统一走来源目录。
  const sourceChoices = React.useMemo(() => {
    const byID = new Map<string, { id: string; name: string; count: number }>()
    for (const info of visibleForTab) {
      const id = chartSourceID(info)
      if (!id) continue
      const existing = byID.get(id)
      if (existing) {
        existing.count++
        continue
      }
      byID.set(id, {
        id,
        name: catalogLabels.get(id) || info.sourceLabel || info.chart.provider || id,
        count: 1,
      })
    }
    return [...byID.values()].sort((a, b) => b.count - a.count || a.name.localeCompare(b.name, 'zh-CN'))
  }, [visibleForTab, catalogLabels])

  const chartSourceName = (info: ChartInfo) =>
    info.sourceLabel ||
    catalogLabels.get(chartSourceID(info)) ||
    info.chart.provider ||
    '未知来源'
  const filteredCharts = React.useMemo(
    () => filterCharts(charts, filters, pendingByChart, tab),
    [charts, filters, pendingByChart, tab],
  )
  const activeId = React.useMemo(() => {
    const current = filteredCharts.find(info => info.chart.id === selected)
    return current?.chart.id || filteredCharts[0]?.chart.id || ''
  }, [filteredCharts, selected])
  const activeInfo = charts.find(c => c.chart.id === activeId)
  const chart = activeInfo?.chart
  const deleted = !!chart?.deleted
  const prefsHydrated = React.useRef('')

  React.useEffect(() => {
    if (!activeId) return
    const prefs = loadChartPrefs(activeId)
    if (prefs) {
      setFetchRange(prefs.range)
      setEntryFilters({
        status: prefs.entryFilter,
        q: prefs.entryQuery,
        rankFrom: prefs.rankFrom,
        rankTo: prefs.rankTo,
        minScore: prefs.minScore,
        maxScore: prefs.maxScore,
      })
      setAppliedQuery(prefs.entryQuery.trim())
      setPageSize(prefs.pageSize)
      setIncremental(prefs.incremental)
    } else {
      setFetchRange('50')
      setEntryFilters(EMPTY_ENTRY_FILTERS)
      setAppliedQuery('')
      setPageSize(20)
      setIncremental(false)
    }
    prefsHydrated.current = activeId
  }, [activeId])

  React.useEffect(() => {
    if (!activeId || prefsHydrated.current !== activeId) return
    const timer = setTimeout(() => {
      saveChartPrefs(activeId, {
        range: fetchRange,
        entryFilter: entryFilters.status,
        pageSize,
        incremental,
        entryQuery: entryFilters.q,
        rankFrom: entryFilters.rankFrom,
        rankTo: entryFilters.rankTo,
        minScore: entryFilters.minScore,
        maxScore: entryFilters.maxScore,
      })
    }, 250)
    return () => clearTimeout(timer)
  }, [activeId, fetchRange, entryFilters, pageSize, incremental])
  const hasFilters = countActiveFilters(filters) > 0
  const advancedFilterCount = countActiveFilters({ ...filters, q: '', source: 'all' })
  const sourceOptions = React.useMemo(() => {
    const opts = [
      { value: 'all', label: '全部来源' },
      ...sourceChoices.map(src => ({ value: src.id, label: `${src.name} · ${src.count}` })),
    ]
    if (filters.source !== 'all' && !opts.some(o => o.value === filters.source)) {
      opts.push({
        value: filters.source,
        label: `${catalogLabels.get(filters.source) || filters.source} · 0`,
      })
    }
    return opts
  }, [sourceChoices, filters.source, catalogLabels])
  const groupedCharts = React.useMemo(() => {
    const order = new Map(sourceChoices.map((src, index) => [src.id.toLowerCase(), index]))
    const groups = new Map<string, { id: string; name: string; items: ChartInfo[] }>()
    for (const info of filteredCharts) {
      const id = chartSourceID(info)
      let group = groups.get(id)
      if (!group) {
        group = { id, name: chartSourceName(info), items: [] }
        groups.set(id, group)
      }
      group.items.push(info)
    }
    const byName = (a: ChartInfo, b: ChartInfo) => a.chart.name.localeCompare(b.chart.name, 'zh-CN')
    return [...groups.values()]
      .map(group => ({ ...group, items: group.items.sort(byName) }))
      .sort((a, b) => {
        const ai = order.get(a.id) ?? Number.MAX_SAFE_INTEGER
        const bi = order.get(b.id) ?? Number.MAX_SAFE_INTEGER
        if (ai !== bi) return ai - bi
        return a.name.localeCompare(b.name, 'zh-CN')
      })
  }, [filteredCharts, sourceChoices])

  const latestQuery = useQuery<LatestResponse>({
    queryKey: ['chart-latest', activeId, page, pageSize, entryQuerySpec],
    queryFn: () =>
      fetchJSON(
        `/api/charts/${encodeURIComponent(activeId)}/latest?${entryQueryParams(entryQuerySpec, page, pageSize)}`,
      ),
    enabled: !!activeId,
    // 快照、采集箱或下载状态变化都要尽快回显；没有进行中的条目时退到 15 秒。
    refetchInterval: query => {
      const data = query.state.data
      const statuses = Object.values(data?.statuses || {})
      if (statuses.some(status => ['pending', 'queued', 'downloading'].includes(status))) return 3000
      if ((data?.snapshot?.entries || []).some(entry => !entry.coverUrl)) return 3000
      return 15000
    },
    refetchOnWindowFocus: true,
  })
  const detailAllQuery = useQuery<LatestResponse>({
    queryKey: ['chart-latest-all', activeId, entryQuerySpec],
    queryFn: () =>
      fetchJSON(
        `/api/charts/${encodeURIComponent(activeId)}/latest?${entryQueryParams(entryQuerySpec, 0, 500)}`,
      ),
    enabled: !!activeId && !!detailEntry,
    staleTime: 15_000,
  })
  const snapshot = latestQuery.data?.snapshot
  const total = latestQuery.data?.total ?? snapshot?.total ?? 0
  const pages = Math.max(1, Math.ceil(total / pageSize))
  const facets = latestQuery.data?.facets
  const entryStatus = latestQuery.data?.statuses || {}
  const detailEntries = detailAllQuery.data?.snapshot?.entries || snapshot?.entries || []
  const detailStatus = detailAllQuery.data?.statuses || entryStatus
  const detailIndex = detailEntry ? detailEntries.findIndex(e => e.token === detailEntry.token) : -1

  React.useEffect(() => {
    setPage(0)
  }, [
    activeId, pageSize, appliedQuery,
    entryFilters.status, entryFilters.rankFrom, entryFilters.rankTo,
    entryFilters.minScore, entryFilters.maxScore,
  ])

  React.useEffect(() => {
    // 分页查询切换时 data 会短暂为空；此时 total=0 不能把用户强行拉回第一页。
    if (!latestQuery.isSuccess || total <= 0) return
    if (page > 0 && page >= pages) setPage(Math.max(0, pages - 1))
  }, [page, pages, total, latestQuery.isSuccess])

  React.useEffect(() => {
    if (!activeId || selected === activeId) return
    setSelected(activeId)
  }, [activeId, selected])

  React.useEffect(() => {
    setSearchParams(prev => {
      const next = new URLSearchParams(prev)
      const put = (key: string, value: string) => {
        if (value) next.set(key, value)
        else next.delete(key)
      }
      put('q', filters.q.trim())
      put('source', filters.source === 'all' ? '' : filters.source)
      put('tab', tab === 'favorites' ? '' : tab)
      put('snapshot', filters.snapshot === 'all' ? '' : filters.snapshot)
      put('pending', filters.pending === 'all' ? '' : filters.pending)
      put('kind', filters.kind === 'all' ? '' : filters.kind)
      put('chart', activeId)
      if (next.toString() === prev.toString()) return prev
      return next
    }, { replace: true })
  }, [filters, tab, activeId, setSearchParams])

  const patchFilters = (patch: Partial<ChartFilters>) => {
    setFilters(prev => ({ ...prev, ...patch }))
    setPage(0)
  }

  const changeTab = (next: ChartTab) => {
    setTab(next)
    setSelected('')
    setPage(0)
  }

  const resetFilters = () => {
    setFilters(EMPTY_CHART_FILTERS)
    setPage(0)
  }

  const patchEntryFilters = (patch: Partial<ChartEntryFilters>) => {
    setEntryFilters(prev => ({ ...prev, ...patch }))
  }

  const resetEntryFilters = () => {
    setEntryFilters(EMPTY_ENTRY_FILTERS)
    setAppliedQuery('')
  }

  const runFetch = async (id: string) => {
    const range = parseScrapeRange(fetchRange)
    if (!range) {
      toast.error('抓取数量格式不对，例如 500 或 2,3')
      return
    }
    if (range.skip + range.limit > 500) {
      toast.error('单次最多抓取 500 条（含起点偏移）')
      return
    }
    setBusy(id)
    try {
      const r = await post<{
        ok: boolean
        unchanged?: boolean
        error?: string
        snapshot?: Snapshot
        summary?: { total: number; new: number; existing: number; ignored: number }
      }>(
        `/api/charts/${encodeURIComponent(id)}/fetch`,
        { limit: range.limit, skip: range.skip, incremental },
      )
      if (!r.ok) throw new Error(r.error || '抓取失败')
      const summary = r.summary
      if (r.unchanged) {
        toast.success(`榜单没有变化 · ${summary?.total ?? 0} 条 · 已忽略 ${summary?.ignored ?? 0}`)
      } else {
        toast.success(`已抓取 ${summary?.total ?? r.snapshot?.total ?? 0} 条 · 新增 ${summary?.new ?? 0} · 已有 ${summary?.existing ?? 0} · 忽略 ${summary?.ignored ?? 0}`)
      }
      setPage(0)
      await qc.invalidateQueries({ queryKey: ['charts'] })
      await qc.invalidateQueries({ queryKey: ['chart-latest', id] })
      await qc.invalidateQueries({ queryKey: ['chart-latest-all', id] })
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const stageChart = async () => {
    if (!activeId) return
    setImporting(true)
    try {
      const r = await post<{ ok: boolean; staged?: number; skipped?: number; error?: string }>(
        `/api/charts/${encodeURIComponent(activeId)}/stage`,
        { limit: 20 },
      )
      if (!r.ok) throw new Error(r.error || '加入采集箱失败')
      toast.success(`已加入采集箱 ${r.staged || 0} 条，跳过 ${r.skipped || 0} 条`)
      await qc.invalidateQueries({ queryKey: ['state'] })
      await qc.invalidateQueries({ queryKey: ['inbox-counts'] })
      await qc.invalidateQueries({ queryKey: ['chart-inbox', activeId] })
      await qc.invalidateQueries({ queryKey: ['chart-latest', activeId] })
      await qc.invalidateQueries({ queryKey: ['chart-latest-all', activeId] })
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setImporting(false)
    }
  }

  const ingestChart = async (token?: string) => {
    if (!activeId) return
    setIngesting(true)
    try {
      const r = await post<{
        ok: boolean
        result?: { applied: number; skipped: number; queued: number; downloadFailed: number }
        error?: string
      }>(`/api/charts/${encodeURIComponent(activeId)}/ingest`, token ? { token, download: true } : { limit: 20, download: true })
      if (!r.ok) throw new Error(r.error || '入库并下载失败')
      const res = r.result
      toast.success(
        `已入库 ${res?.applied || 0} 条，入队 ${res?.queued || 0} 条${res?.downloadFailed ? `，${res.downloadFailed} 条未能入队` : ''}`,
      )
      await qc.invalidateQueries({ queryKey: ['state'] })
      await qc.invalidateQueries({ queryKey: ['inbox-counts'] })
      await qc.invalidateQueries({ queryKey: ['chart-inbox', activeId] })
      await qc.invalidateQueries({ queryKey: ['chart-latest', activeId] })
      await qc.invalidateQueries({ queryKey: ['chart-latest-all', activeId] })
      return true
    } catch (e) {
      toast.error((e as Error).message)
      return false
    } finally {
      setIngesting(false)
    }
  }

  const toggleFavorite = async (id: string, favorite: boolean) => {
    setFavoriteBusy(id)
    try {
      const r = await post<{ ok: boolean; error?: string }>(`/api/charts/${encodeURIComponent(id)}/favorite`, {
        favorite,
      })
      if (!r.ok) throw new Error(r.error || '更新收藏失败')
      await qc.invalidateQueries({ queryKey: ['charts'] })
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setFavoriteBusy('')
    }
  }

  const addInbox = async (entry: ChartEntry) => {
    try {
      const r = await post<{ ok: boolean; error?: string }>(
        `/api/charts/${encodeURIComponent(activeId)}/inbox`,
        { token: entry.token },
      )
      if (!r.ok) throw new Error(r.error || '加入采集箱失败')
      toast.success('已加入采集箱')
      await qc.invalidateQueries({ queryKey: ['state'] })
      await qc.invalidateQueries({ queryKey: ['inbox-counts'] })
      await qc.invalidateQueries({ queryKey: ['chart-inbox', activeId] })
      await qc.invalidateQueries({ queryKey: ['chart-latest', activeId] })
      await qc.invalidateQueries({ queryKey: ['chart-latest-all', activeId] })
      return true
    } catch (e) {
      toast.error((e as Error).message)
      return false
    }
  }

  const ignoreChart = async (entry: ChartEntry) => {
    try {
      const r = await post<{ ok: boolean; ignored?: boolean; error?: string }>(
        `/api/charts/${encodeURIComponent(activeId)}/ignore`,
        { token: entry.token, undo: entryStatus[entry.token] === 'ignored' },
      )
      if (!r.ok) throw new Error(r.error || '忽略失败')
      toast.success(r.ignored ? '已忽略，后续抓取会跳过' : '已取消忽略')
      await qc.invalidateQueries({ queryKey: ['inbox-counts'] })
      await qc.invalidateQueries({ queryKey: ['chart-inbox', activeId] })
      await qc.invalidateQueries({ queryKey: ['chart-latest', activeId] })
      await qc.invalidateQueries({ queryKey: ['chart-latest-all', activeId] })
      return true
    } catch (e) {
      toast.error((e as Error).message)
      return false
    }
  }

  const advanceDetail = (entry: ChartEntry) => {
    const at = detailEntries.findIndex(item => item.token === entry.token)
    const next = at >= 0 ? detailEntries[at + 1] : null
    setDetailEntry(next || null)
  }

  const openMaintain = () => {    if (!chart) return
    setRenameValue(chart.name)
    setAutoMode(chart.autoMode || 'off')
    setMaintainOpen(true)
  }

  const saveAutoMode = async () => {
    if (!activeId) return
    try {
      const r = await post<{ ok: boolean; chart?: Chart; error?: string }>(
        `/api/charts/${encodeURIComponent(activeId)}/auto`,
        { mode: autoMode },
      )
      if (!r.ok) throw new Error(r.error || '保存自动策略失败')
      await qc.invalidateQueries({ queryKey: ['charts'] })
      toast.success('自动策略已保存')
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  const renameChart = async () => {
    if (!activeId || !renameValue.trim()) return
    try {
      const r = await post<{ ok: boolean; error?: string }>(
        `/api/charts/${encodeURIComponent(activeId)}/rename`,
        { name: renameValue.trim() },
      )
      if (!r.ok) throw new Error(r.error || '改名失败')
      toast.success('已改名')
      setMaintainOpen(false)
      await qc.invalidateQueries({ queryKey: ['charts'] })
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  const clearSnapshots = async () => {
    if (!activeId || !chart) return
    const ok = await confirmAction({
      title: `清空「${chart.name}」的历史快照？`,
      description: '榜单定义保留，下一次抓取会从空历史重新开始。',
      confirmText: '清空',
      danger: true,
    })
    if (!ok) return
    try {
      const r = await post<{ ok: boolean; error?: string }>(
        `/api/charts/${encodeURIComponent(activeId)}/clear`,
        {},
      )
      if (!r.ok) throw new Error(r.error || '清空失败')
      toast.success('历史快照已清空')
      setMaintainOpen(false)
      setPage(0)
      await qc.invalidateQueries({ queryKey: ['charts'] })
      await qc.invalidateQueries({ queryKey: ['chart-latest', activeId] })
      await qc.invalidateQueries({ queryKey: ['chart-latest-all', activeId] })
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  const deleteChart = async (id = activeId) => {
    const info = charts.find(c => c.chart.id === id)
    if (!id || !info) return
    const ok = await confirmAction({
      title: `删除榜单「${info.chart.name}」？`,
      description: '会移到「已删除」，历史快照保留；之后可以恢复或彻底删除。',
      confirmText: '移到已删除',
      danger: true,
    })
    if (!ok) return
    try {
      const res = await fetch(`/api/charts/${encodeURIComponent(id)}`, { method: 'DELETE' })
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      toast.success('已移到「已删除」')
      setMaintainOpen(false)
      if (selected === id) setSelected('')
      setPage(0)
      await qc.invalidateQueries({ queryKey: ['charts'] })
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  const restoreChart = async (id: string) => {
    try {
      const r = await post<{ ok: boolean; error?: string }>(`/api/charts/${encodeURIComponent(id)}/restore`, {})
      if (!r.ok) throw new Error(r.error || '恢复失败')
      toast.success('榜单已恢复，默认保持停用')
      setTab('all')
      setSelected(id)
      await qc.invalidateQueries({ queryKey: ['charts'] })
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  const purgeChart = async (id: string) => {
    const info = charts.find(c => c.chart.id === id)
    const name = info?.chart.name || id
    const ok = await confirmAction({
      title: `彻底删除榜单「${name}」？`,
      description: '榜单定义和全部历史快照都会删除，无法恢复。',
      confirmText: '彻底删除',
      danger: true,
    })
    if (!ok) return
    try {
      const res = await fetch(`/api/charts/${encodeURIComponent(id)}?purge=1`, { method: 'DELETE' })
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      toast.success('榜单已彻底删除')
      if (selected === id) setSelected('')
      await qc.invalidateQueries({ queryKey: ['charts'] })
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  const installPlatform = async (p: PlatformInfo) => {
    setPlatformBusy(p.id)
    try {
      const r = await post<{ ok: boolean; error?: string; charts?: ChartInfo[] }>(
        `/api/platforms/${encodeURIComponent(p.id)}/install`,
        {},
      )
      if (!r.ok) throw new Error(r.error || '引入平台失败')
      await qc.invalidateQueries({ queryKey: ['platforms'] })
      await qc.invalidateQueries({ queryKey: ['charts'] })
      const first = r.charts?.[0]?.chart.id
      if (p.mode === 'chart' && first) setSelected(first)
      if (p.mode === 'chart') setCustomOpen(false)
      if (p.mode === 'link') {
        toast.success(`${p.name} 已启用单条链接支持`)
        toast.info('这个平台没有榜单；请到收件箱直接粘贴链接')
      } else {
        toast.success(`${p.name} 已引入榜单`)
      }
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setPlatformBusy('')
    }
  }

  const customDraftKey = `${custom.name}\u0000${custom.provider}\u0000${custom.period}\u0000${custom.url}`
  const updateCustom: React.Dispatch<React.SetStateAction<typeof custom>> = value => {
    setCustom(value)
    setProbe(null)
  }

  const probeChart = async () => {
    setProbing(true)
    try {
      const inferred = inferChartSource(custom.url)
      const r = await post<ChartProbeResult>('/api/charts/test', {
        name: custom.name,
        provider: inferred.provider,
        engine: inferred.engine,
        kind: inferred.kind,
        period: inferred.period,
        url: inferred.engine === 'bilibili' ? '' : custom.url,
      })
      if (!r.ok) throw new Error(r.error || '测试失败')
      setProbe({ key: customDraftKey, result: r })
    } catch (e) {
      setProbe({ key: customDraftKey, result: { ok: false, error: (e as Error).message } })
    } finally {
      setProbing(false)
    }
  }

  const createChart = async () => {
    try {
      if (!probe || probe.key !== customDraftKey || !probe.result.ok) {
        toast.error('请先测试抓取，成功后再添加')
        return
      }
      const inferred = inferChartSource(custom.url)
      const r = await post<{ ok: boolean; chart?: Chart; error?: string }>('/api/charts', {
        name: custom.name,
        provider: inferred.provider,
        engine: inferred.engine,
        kind: inferred.kind,
        period: inferred.period,
        url: inferred.engine === 'bilibili' ? '' : custom.url,
      })
      if (!r.ok || !r.chart) throw new Error(r.error || '创建失败')
      setSelected(r.chart.id)
      setTab('all')
      setCustomOpen(false)
      setProbe(null)
      setCustom({ name: '', provider: 'auto', period: 'all', url: '' })
      await qc.invalidateQueries({ queryKey: ['charts'] })
      toast.success('榜单已添加')
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  return (
    <Page>
      {embedded ? null : (
        <PageHeader
          title="获取数据"
          meta={<span>{allCount} 个榜单 · 默认显示收藏</span>}
        />
      )}

      <PageToolbar>
        <ChartFiltersBar
          tab={tab}
          filters={filters}
          chartsCount={allCount}
          favoriteCount={favoriteCount}
          deletedCount={deletedCount}
          hasFilters={hasFilters}
          advancedFilterCount={advancedFilterCount}
          sourceOptions={sourceOptions}
          onTabChange={changeTab}
          onPatch={patchFilters}
          onReset={resetFilters}
          onAddChart={() => { setAddMode('platform'); setCustomOpen(true) }}
        />
      </PageToolbar>

      <PageBody scroll={false} className="px-5 pb-4">
        <div className="grid h-full min-h-0 gap-4 xl:grid-cols-[minmax(360px,420px)_minmax(0,1fr)]">
        <ChartList
          groups={groupedCharts}
          total={visibleForTab.length}
          filtered={filteredCharts.length}
          loading={chartsQuery.isLoading}
          activeId={activeId}
          pendingByChart={pendingByChart}
          sourceName={chartSourceName}
          favoriteBusy={favoriteBusy}
          onSelect={setSelected}
          onToggleFavorite={(id, value) => void toggleFavorite(id, value)}
          onRestore={id => void restoreChart(id)}
          onPurge={id => void purgeChart(id)}
          onDelete={id => void deleteChart(id)}
        />

        <Card className="flex h-[70vh] min-h-[520px] min-w-0 flex-col overflow-hidden xl:h-full xl:min-h-0">
          <div className="border-b border-border px-5 py-4">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="min-w-0">
                <div className="flex min-w-0 flex-wrap items-center gap-2">
                  <h2 className="truncate text-title">
                    {filteredCharts.length ? chart?.name || '选择榜单' : '没有匹配的榜单'}
                  </h2>
                  {deleted ? <Badge tone="danger">已删除</Badge> : null}
                </div>
                <div className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-meta text-subtle">
                  <span>{activeInfo ? chartSourceName(activeInfo) : '—'}</span>
                  <span>·</span>
                  <span>{kindLabel(chart?.kind)}</span>
                  {snapshot ? (
                    <>
                      <span>·</span>
                      <span>{total} 条</span>
                      <span>·</span>
                      <span>{snapshot.capturedAt}</span>
                    </>
                  ) : null}
                </div>
              </div>
              <div className="flex shrink-0 flex-wrap items-center gap-1.5">
                {activeInfo?.pageUrl ? (
                  <Button size="icon-sm" variant="ghost" asChild title="打开榜单页面">
                    <a href={activeInfo.pageUrl} target="_blank" rel="noreferrer" aria-label="打开榜单页面">
                      <ExternalLink className="size-3.5" />
                    </a>
                  </Button>
                ) : null}
                <Button
                  size="icon-sm"
                  variant="ghost"
                  disabled={!chart || deleted}
                  onClick={() => setHistoryOpen(true)}
                  title="历史快照"
                  aria-label="历史快照"
                >
                  <History className="size-3.5" />
                </Button>
                <Button
                  size="icon-sm"
                  variant="ghost"
                  disabled={!chart || deleted}
                  onClick={openMaintain}
                  title="维护榜单"
                  aria-label="维护榜单"
                >
                  <Settings2 className="size-3.5" />
                </Button>
                <Button size="sm" variant="outline" disabled={!chart || deleted} onClick={() => setInboxOpen(true)}>
                  <Inbox className="size-3.5" /> 采集箱 {pendingByChart[activeId] || 0}
                </Button>
                <div className="flex items-center gap-0.5">
                  {['50', '100', '500'].map(value => (
                    <Button
                      key={value}
                      size="sm"
                      variant={fetchRange === value ? 'outline' : 'ghost'}
                      className="h-7 px-1.5 text-meta"
                      aria-label={`抓取前 ${value} 条`}
                      onClick={() => setFetchRange(value)}
                    >
                      {value}
                    </Button>
                  ))}
                </div>
                <div className="relative w-[112px]">
                  <Input
                    type="text"
                    inputMode="numeric"
                    aria-label="抓取数量"
                    aria-invalid={!fetchRangeValid}
                    title="填 500 = 前 500 条；填 2,3 = 第 2 到第 3 条。单次最多 500 条"
                    value={fetchRange}
                    onChange={event => setFetchRange(event.target.value)}
                    className={cn('pr-6 text-right tabular-nums', !fetchRangeValid && 'border-danger')}
                  />
                  <span className="pointer-events-none absolute right-2 top-1/2 -translate-y-1/2 text-meta text-subtle">
                    条
                  </span>
                </div>
                <label className="flex items-center gap-1 text-meta text-muted" title="遇到连续已处理条目后停止保存后续旧数据">
                  <Checkbox checked={incremental} onCheckedChange={value => setIncremental(value === true)} />
                  只抓新增
                </label>
                <Button
                  size="sm"
                  disabled={!activeId || deleted || Boolean(busy) || !fetchRangeValid}
                  title="已忽略和已入库条目会自动跳过"
                  onClick={() => activeId && void runFetch(activeId)}
                >
                  <RefreshCw className={cn('size-3.5', busy === activeId && 'animate-spin')} />
                  抓取
                </Button>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button size="sm" variant="outline" aria-label="更多榜单操作">
                      <MoreHorizontal className="size-3.5" />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuItem
                      disabled={!snapshot || importing || ingesting || deleted}
                      onSelect={() => void stageChart()}
                    >
                      <Inbox className="size-3.5" /> 仅加入采集箱
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      disabled={!snapshot || ingesting || deleted}
                      onSelect={() => void ingestChart()}
                    >
                      <Download className="size-3.5" /> 入库并下载
                    </DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem disabled={!chart || deleted} onSelect={openMaintain}>
                      <Settings2 className="size-3.5" /> 维护榜单
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </div>
            </div>
          </div>
          {deleted ? (
            <div className="flex flex-wrap items-center gap-2 border-b border-danger-soft-border bg-danger-soft px-5 py-2.5">
              <span className="text-caption text-muted">此榜单在「已删除」中，历史快照仍保留；恢复后会保持停用。</span>
              <div className="ml-auto flex items-center gap-1.5">
                <Button size="sm" variant="outline" onClick={() => void restoreChart(chart!.id)}>
                  <RotateCcw className="size-3.5" /> 恢复
                </Button>
                <Button size="sm" variant="ghost" className="text-danger" onClick={() => void purgeChart(chart!.id)}>
                  彻底删除
                </Button>
              </div>
            </div>
          ) : null}
          {filteredCharts.length === 0 ? (
            <div className="flex flex-1 flex-col items-center justify-center gap-4 p-8 text-center">
              <BarChart3 className="size-8 text-subtle" />
              <div>
                <div className="text-body font-medium">
                  {tab === 'favorites' && !hasFilters ? '还没有收藏榜单' : tab === 'deleted' && !hasFilters ? '没有已删除的榜单' : '没有符合条件的榜单'}
                </div>
                <div className="mt-1 max-w-[340px] text-caption leading-relaxed text-muted">
                  {tab === 'favorites' && !hasFilters
                    ? '在「全部」里点星标收藏后，会固定显示在收藏页。'
                    : tab === 'deleted' && !hasFilters
                      ? '删除的榜单会先放在这里，可以恢复或彻底删除。'
                      : '换一个来源或状态，也可以清除筛选后重新查看。'}
                </div>
              </div>
              {hasFilters ? (
                <Button size="sm" variant="outline" onClick={resetFilters}>
                  <RotateCcw className="mr-1 size-3.5" /> 清除筛选
                </Button>
              ) : tab !== 'all' ? (
                <Button size="sm" variant="outline" onClick={() => changeTab('all')}>
                  去「全部」看看
                </Button>
              ) : null}
            </div>
          ) : latestQuery.isLoading ? (
            <div className="space-y-2 p-4">
              <Skeleton className="h-8" />
              <Skeleton className="h-8" />
              <Skeleton className="h-8" />
            </div>
          ) : latestQuery.error ? (
            <div className="p-4">
              <ApiError error={latestQuery.error} />
            </div>
          ) : !snapshot ? (
            <div className="flex flex-1 flex-col items-center justify-center gap-5 p-8 text-center">
              <div className="grid size-16 place-items-center rounded-2xl border border-border bg-surface-2">
                <BarChart3 className="size-7 text-subtle" />
              </div>
              <div>
                <div className="text-title-sm font-medium">还没有抓取记录</div>
                <div className="mt-1 max-w-[360px] text-caption leading-6 text-muted">
                  点击「抓取」获取最新榜单。抓取后可直接入库并下载，也可以先加入采集箱审核。
                </div>
              </div>
              <div className="flex items-center gap-2">
                <Button
                  size="sm"
                  disabled={deleted || !!busy || !fetchRangeValid}
                  onClick={() => activeId && void runFetch(activeId)}
                >
                  <RefreshCw className={cn('mr-1.5 size-3.5', busy === activeId && 'animate-spin')} />
                  立即抓取
                </Button>
                <Button size="sm" variant="outline" disabled={!chart} onClick={() => setInboxOpen(true)}>
                  <Inbox className="mr-1 size-3.5" /> 查看采集箱 {pendingByChart[activeId] || 0}
                </Button>
              </div>
              <div className="grid w-full max-w-[480px] grid-cols-3 gap-2 text-left">
                <div className="rounded-xl border border-border bg-surface-2 p-3">
                  <div className="text-meta uppercase tracking-[.6px] text-subtle">来源</div>
                  <div className="mt-1 truncate text-caption">{activeInfo ? chartSourceName(activeInfo) : '—'}</div>
                </div>
                <div className="rounded-xl border border-border bg-surface-2 p-3">
                  <div className="text-meta uppercase tracking-[.6px] text-subtle">类型</div>
                  <div className="mt-1 truncate text-caption">{kindLabel(chart?.kind)}</div>
                </div>
                <div className="rounded-xl border border-border bg-surface-2 p-3">
                  <div className="text-meta uppercase tracking-[.6px] text-subtle">采集箱</div>
                  <div className="mt-1 truncate text-caption">{pendingByChart[activeId] || 0} 条</div>
                </div>
              </div>
            </div>
          ) : (
            <>
              <ChartEntries
                entries={snapshot.entries || []}
                total={total}
                snapshotTotal={latestQuery.data?.snapshotTotal ?? snapshot?.total ?? total}
                pages={pages}
                page={page}
                pageSize={pageSize}
                filters={entryFilters}
                facets={facets}
                entryStatus={entryStatus}
                columns={chartColumns}
                onPage={setPage}
                onPageSize={setPageSize}
                onFiltersChange={patchEntryFilters}
                onResetFilters={resetEntryFilters}
                onDetail={setDetailEntry}
                onAddInbox={e => void addInbox(e)}
                onIngest={e => void ingestChart(e.token)}
                onIgnore={e => void ignoreChart(e)}
                onOpenLibrary={entry => navigate(`/library?q=${encodeURIComponent(entry.token)}`)}
              />
            </>
          )}
        </Card>
        </div>
      </PageBody>

      <ChartAddDialog
        open={customOpen}
        onOpenChange={setCustomOpen}
        addMode={addMode}
        onAddMode={setAddMode}
        catalogQuery={catalogQuery}
        onCatalogQuery={value => {
          setCatalogQuery(value)
          setPlatformLimit(50)
        }}
        platforms={platforms}
        platformBusy={platformBusy}
        onLoadMore={() => setPlatformLimit(v => v + 100)}
        onInstall={p => void installPlatform(p)}
        custom={custom}
        onCustom={updateCustom}
        probe={probe?.key === customDraftKey ? probe.result : null}
        probing={probing}
        onProbe={() => void probeChart()}
        onCreate={() => void createChart()}
      />

      <ChartMaintainDialog
        open={maintainOpen}
        onOpenChange={setMaintainOpen}
        chartName={chart?.name}
        renameValue={renameValue}
        onRenameValue={setRenameValue}
        onRename={() => void renameChart()}
        autoMode={autoMode}
        onAutoMode={setAutoMode}
        onSaveAutoMode={() => void saveAutoMode()}
        onClear={() => void clearSnapshots()}
        onDelete={() => void deleteChart()}
      />

      <ChartEntryDetailDialog
        entries={detailEntries}
        total={detailAllQuery.data?.total ?? total}
        index={detailIndex}
        chartName={chart?.name}
        inboxStatus={detailStatus}
        onClose={() => setDetailEntry(null)}
        onIndexChange={next => setDetailEntry(detailEntries[next] || null)}
        onAddInbox={async entry => {
          if (await addInbox(entry)) advanceDetail(entry)
        }}
        onIngest={async entry => {
          if (await ingestChart(entry.token)) advanceDetail(entry)
        }}
        onIgnore={async entry => {
          if (await ignoreChart(entry)) advanceDetail(entry)
        }}
      />
      <ChartInboxDialog open={inboxOpen} onOpenChange={setInboxOpen} chart={chart} />
      <ChartHistoryDialog
        open={historyOpen}
        onOpenChange={setHistoryOpen}
        chartId={activeId}
        chartName={chart?.name}
      />
    </Page>
  )
}
