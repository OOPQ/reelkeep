import * as React from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useSearchParams } from 'react-router-dom'
import { BarChart3, ExternalLink, Inbox, RefreshCw, RotateCcw, Settings2 } from 'lucide-react'
import { toast } from 'sonner'
import { post } from '@/lib/api'
import { useAppState } from '@/features/use-app-state'
import { LinkScrapeDialog, ScrapeDialog } from '@/features/acquire/scrape-dialog'
import { confirmAction } from '@/store/confirm'
import { cn } from '@/lib/utils'
import { useResizableColumns } from '@/lib/resizable-columns'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { ApiError } from '@/components/api-error'
import { ChartAddDialog } from './chart-add-dialog'
import { ChartEntries } from './chart-entries'
import { ChartEntryDetailDialog } from './chart-entry-detail'
import { ChartFilters as ChartFiltersBar } from './chart-filters'
import { ChartInboxDialog } from './chart-inbox-dialog'
import { ChartList } from './chart-list'
import { ChartMaintainDialog } from './chart-maintain-dialog'
import { kindLabel } from './chart-utils'
import {
  EMPTY_CHART_FILTERS,
  chartFiltersFromParams,
  chartSourceID,
  countActiveFilters,
  filterCharts,
  type ChartFilters,
} from './chart-views'
import type { Chart, ChartEntry, ChartInfo, LatestResponse, PlatformInfo, Snapshot } from './types'

const CHART_COLUMNS_KEY = 'pektino.chart.columns.v1'
const CHART_COLUMN_DEFAULTS = { rank: 40, cover: 216, token: 150, score: 72, status: 82, actions: 76 }
const CHART_COLUMN_MINS = { rank: 32, cover: 96, token: 80, score: 56, status: 66, actions: 60 }
const CHART_COLUMN_MAXS = { rank: 80, cover: 480, token: 360, score: 160, status: 180, actions: 140 }

async function fetchJSON<T>(path: string): Promise<T> {
  const res = await fetch(path, { cache: 'no-store' })
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return res.json() as Promise<T>
}

export function ChartsPage() {
  const qc = useQueryClient()
  const [searchParams, setSearchParams] = useSearchParams()
  const [pageSize, setPageSize] = React.useState(20)
  const [fetchLimit, setFetchLimit] = React.useState(50)
  const [page, setPage] = React.useState(0)
  const [entryFilter, setEntryFilter] = React.useState('all')
  const [selected, setSelected] = React.useState(searchParams.get('chart') || '')
  const normalizedFetchLimit = Math.min(200, Math.max(1, Math.round(fetchLimit || 50)))
  const [busy, setBusy] = React.useState('')
  const [importing, setImporting] = React.useState(false)
  const [customOpen, setCustomOpen] = React.useState(false)
  const [addMode, setAddMode] = React.useState<'platform' | 'custom'>('platform')
  const [custom, setCustom] = React.useState({ name: '', provider: 'auto', period: 'all', url: '' })
  const [maintainOpen, setMaintainOpen] = React.useState(false)
  const [renameValue, setRenameValue] = React.useState('')
  const [catalogQuery, setCatalogQuery] = React.useState('')
  const [platformBusy, setPlatformBusy] = React.useState('')
  const [platformLimit, setPlatformLimit] = React.useState(50)
  const [scrapeOpen, setScrapeOpen] = React.useState(false)
  const [scrapeMode, setScrapeMode] = React.useState<'online' | 'local'>('online')
  const [linkOpen, setLinkOpen] = React.useState(false)
  const [inboxOpen, setInboxOpen] = React.useState(false)
  const [detailEntry, setDetailEntry] = React.useState<ChartEntry | null>(null)
  const [filters, setFilters] = React.useState<ChartFilters>(() => chartFiltersFromParams(searchParams))
  const [favoriteBusy, setFavoriteBusy] = React.useState('')
  const chartColumns = useResizableColumns(CHART_COLUMNS_KEY, CHART_COLUMN_DEFAULTS, {
    min: CHART_COLUMN_MINS,
    max: CHART_COLUMN_MAXS,
  })
  const { data: appState } = useAppState()

  const chartsQuery = useQuery<{ ok: boolean; charts: ChartInfo[] }>({
    queryKey: ['charts'],
    queryFn: () => fetchJSON('/api/charts'),
    refetchInterval: 30000,
  })
  const externalSources = useQuery<{
    ok: boolean
    items: Array<{ id: string; name: string; origin?: string; enabled?: boolean; runtime?: string }>
  }>({
    queryKey: ['sources'],
    queryFn: () => fetchJSON('/api/sources'),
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

  const sourceChoices = React.useMemo(() => {
    const byID = new Map<string, { id: string; name: string; origin: 'builtin' | 'imported'; enabled: boolean; platform?: boolean }>()
    for (const src of appState?.sources || []) {
      byID.set(src.key.toLowerCase(), {
        id: src.key,
        name: src.name || src.key,
        origin: src.origin === 'builtin' ? 'builtin' : 'imported',
        enabled: true,
      })
    }
    for (const src of externalSources.data?.items || []) {
      const id = (src.id || '').toLowerCase()
      if (!id) continue
      const old = byID.get(id)
      byID.set(id, {
        id: src.id,
        name: src.name || old?.name || src.id,
        origin: src.origin === 'builtin' ? 'builtin' : 'imported',
        enabled: old?.enabled ?? src.enabled ?? true,
      })
    }
    for (const info of charts) {
      const id = chartSourceID(info)
      if (!id || byID.has(id)) continue
      const label = info.chart.provider || info.chart.sourceId || id
      byID.set(id, {
        id: label,
        name: label ? label.charAt(0).toUpperCase() + label.slice(1) : id,
        origin: 'builtin',
        enabled: true,
        platform: true,
      })
    }
    return [...byID.values()].sort((a, b) => {
      if (a.platform !== b.platform) return a.platform ? -1 : 1
      if (a.origin !== b.origin) return a.origin === 'builtin' ? -1 : 1
      return a.name.localeCompare(b.name, 'zh-CN')
    })
  }, [appState?.sources, externalSources.data?.items, charts])

  const chartSourceName = (info: ChartInfo) =>
    info.sourceLabel ||
    sourceChoices.find(s => s.id.toLowerCase() === chartSourceID(info))?.name ||
    info.chart.provider ||
    '其他'
  const chartCountBySource = React.useMemo(() => {
    const out: Record<string, number> = {}
    for (const info of charts) out[chartSourceID(info)] = (out[chartSourceID(info)] || 0) + 1
    return out
  }, [charts])
  const filteredCharts = React.useMemo(
    () => filterCharts(charts, filters, pendingByChart),
    [charts, filters, pendingByChart],
  )
  const activeId = React.useMemo(() => {
    const current = filteredCharts.find(info => info.chart.id === selected)
    return current?.chart.id || filteredCharts[0]?.chart.id || ''
  }, [filteredCharts, selected])
  const activeInfo = charts.find(c => c.chart.id === activeId)
  const chart = activeInfo?.chart
  const favoriteCount = charts.filter(c => c.chart.favorite).length
  const hasFilters = countActiveFilters(filters) > 0
  const advancedFilterCount = countActiveFilters({ ...filters, q: '', source: 'all', favorites: 'all' })
  const sourceOptions = React.useMemo(
    () => [
      { value: 'all', label: '全部来源' },
      ...sourceChoices.map(src => ({
        value: src.id.toLowerCase(),
        label: `${src.name} · ${chartCountBySource[src.id.toLowerCase()] || 0}`,
      })),
    ],
    [sourceChoices, chartCountBySource],
  )
  const groupedCharts = React.useMemo(() => {
    const order = new Map(sourceChoices.map((src, index) => [src.id.toLowerCase(), index]))
    const favorites: ChartInfo[] = []
    const groups = new Map<string, { id: string; name: string; items: ChartInfo[] }>()
    for (const info of filteredCharts) {
      if (info.chart.favorite) {
        favorites.push(info)
        continue
      }
      const id = chartSourceID(info)
      let group = groups.get(id)
      if (!group) {
        group = { id, name: chartSourceName(info), items: [] }
        groups.set(id, group)
      }
      group.items.push(info)
    }
    const byName = (a: ChartInfo, b: ChartInfo) => a.chart.name.localeCompare(b.chart.name, 'zh-CN')
    const rest = [...groups.values()]
      .map(group => ({ ...group, items: group.items.sort(byName) }))
      .sort((a, b) => {
        const ai = order.get(a.id) ?? Number.MAX_SAFE_INTEGER
        const bi = order.get(b.id) ?? Number.MAX_SAFE_INTEGER
        if (ai !== bi) return ai - bi
        return a.name.localeCompare(b.name, 'zh-CN')
      })
    return favorites.length
      ? [{ id: '__favorites__', name: '收藏', items: favorites.sort(byName) }, ...rest]
      : rest
  }, [filteredCharts, sourceChoices])

  const chartStatus = useQuery<{
    ok: boolean
    statuses: Record<string, string>
    counts: Record<string, number>
  }>({
    queryKey: ['chart-status', activeId],
    queryFn: () => fetchJSON(`/api/charts/${encodeURIComponent(activeId)}/inbox-status`),
    enabled: !!activeId,
    refetchInterval: 15000,
  })
  const entryStatus = chartStatus.data?.statuses || {}

  const latestQuery = useQuery<LatestResponse>({
    queryKey: ['chart-latest', activeId, page, pageSize, entryFilter],
    queryFn: () =>
      fetchJSON(
        `/api/charts/${encodeURIComponent(activeId)}/latest?offset=${page * pageSize}&limit=${pageSize}` +
          (entryFilter === 'all' ? '' : `&status=${encodeURIComponent(entryFilter)}`),
      ),
    enabled: !!activeId,
    refetchInterval: q => (q.state.data?.snapshot?.entries || []).some(e => !e.coverUrl) ? 3000 : false,
  })
  const detailAllQuery = useQuery<LatestResponse>({
    queryKey: ['chart-latest-all', activeId],
    queryFn: () =>
      fetchJSON(`/api/charts/${encodeURIComponent(activeId)}/latest?offset=0&limit=200`),
    enabled: !!activeId && !!detailEntry,
    staleTime: 15_000,
  })
  const snapshot = latestQuery.data?.snapshot
  const total = latestQuery.data?.total ?? snapshot?.total ?? 0
  const pages = Math.max(1, Math.ceil(total / pageSize))
  const detailEntries = detailAllQuery.data?.snapshot?.entries || snapshot?.entries || []
  const detailIndex = detailEntry ? detailEntries.findIndex(e => e.token === detailEntry.token) : -1

  React.useEffect(() => {
    setPage(0)
  }, [activeId, pageSize, entryFilter])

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
      put('favorites', filters.favorites === 'only' ? '1' : '')
      put('enabled', filters.enabled === 'all' ? '' : filters.enabled)
      put('snapshot', filters.snapshot === 'all' ? '' : filters.snapshot)
      put('pending', filters.pending === 'all' ? '' : filters.pending)
      put('kind', filters.kind === 'all' ? '' : filters.kind)
      put('chart', activeId)
      if (next.toString() === prev.toString()) return prev
      return next
    }, { replace: true })
  }, [filters, activeId, setSearchParams])

  const patchFilters = (patch: Partial<ChartFilters>) => {
    setFilters(prev => ({ ...prev, ...patch }))
    setPage(0)
  }

  const resetFilters = () => {
    setFilters(EMPTY_CHART_FILTERS)
    setPage(0)
  }

  const runFetch = async (id: string, limit = normalizedFetchLimit) => {
    setBusy(id)
    try {
      const r = await post<{ ok: boolean; unchanged?: boolean; error?: string; snapshot?: Snapshot }>(
        `/api/charts/${encodeURIComponent(id)}/fetch`,
        { limit },
      )
      if (!r.ok) throw new Error(r.error || '抓取失败')
      toast.success(r.unchanged ? '榜单没有变化' : `已抓取 ${r.snapshot?.total || 0} 条`)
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

  const importChart = async () => {
    if (!activeId) return
    setImporting(true)
    try {
      const r = await post<{ ok: boolean; staged?: number; skipped?: number; error?: string }>(
        `/api/charts/${encodeURIComponent(activeId)}/stage`,
        { limit: 20 },
      )
      if (!r.ok) throw new Error(r.error || '加入待入库失败')
      toast.success(`已加入待入库 ${r.staged || 0} 条，跳过 ${r.skipped || 0} 条`)
      await qc.invalidateQueries({ queryKey: ['state'] })
      await qc.invalidateQueries({ queryKey: ['inbox-counts'] })
      await qc.invalidateQueries({ queryKey: ['chart-inbox', activeId] })
      await qc.invalidateQueries({ queryKey: ['chart-status', activeId] })
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setImporting(false)
    }
  }

  const toggleChart = async (id: string, enabled: boolean) => {
    try {
      const r = await post<{ ok: boolean; error?: string }>(`/api/charts/${encodeURIComponent(id)}/toggle`, {
        enabled,
      })
      if (!r.ok) throw new Error(r.error || '更新失败')
      await qc.invalidateQueries({ queryKey: ['charts'] })
    } catch (e) {
      toast.error((e as Error).message)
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
      if (!r.ok) throw new Error(r.error || '加入待入库失败')
      toast.success('已加入待入库')
      await qc.invalidateQueries({ queryKey: ['state'] })
      await qc.invalidateQueries({ queryKey: ['inbox-counts'] })
      await qc.invalidateQueries({ queryKey: ['chart-inbox', activeId] })
      await qc.invalidateQueries({ queryKey: ['chart-status', activeId] })
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  const openMaintain = () => {
    if (!chart) return
    setRenameValue(chart.name)
    setMaintainOpen(true)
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

  const deleteChart = async () => {
    if (!activeId || !chart) return
    const ok = await confirmAction({
      title: `删除榜单「${chart.name}」？`,
      description: '会从榜单列表移除，并一并删除它的历史快照。内置榜单下次启动不会被自动恢复。',
      confirmText: '删除',
      danger: true,
    })
    if (!ok) return
    try {
      const res = await fetch(`/api/charts/${encodeURIComponent(activeId)}?purge=1`, { method: 'DELETE' })
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      toast.success('榜单已删除')
      setMaintainOpen(false)
      setSelected('')
      setPage(0)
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

  const createChart = async () => {
    try {
      const r = await post<{ ok: boolean; chart?: Chart; error?: string }>('/api/charts', {
        name: custom.name,
        provider: custom.provider,
        engine: custom.provider === 'bilibili' ? 'bilibili' : 'ytdlp',
        kind: custom.provider === 'bilibili' ? 'numeric' : 'latest',
        period: custom.provider === 'bilibili' ? custom.period : '',
        url: custom.provider === 'bilibili' ? '' : custom.url,
      })
      if (!r.ok || !r.chart) throw new Error(r.error || '创建失败')
      setSelected(r.chart.id)
      setCustomOpen(false)
      setCustom({ name: '', provider: 'auto', period: 'all', url: '' })
      await qc.invalidateQueries({ queryKey: ['charts'] })
      toast.success('榜单已添加')
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  return (
    <div className="mx-auto flex min-h-full w-full max-w-[1600px] flex-col gap-4 p-4 xl:h-full xl:min-h-0 xl:overflow-hidden">
      <ChartFiltersBar
        filters={filters}
        chartsCount={charts.length}
        favoriteCount={favoriteCount}
        hasFilters={hasFilters}
        advancedFilterCount={advancedFilterCount}
        sourceOptions={sourceOptions}
        onPatch={patchFilters}
        onReset={resetFilters}
        onLinkScrape={() => setLinkOpen(true)}
        onLocalScrape={() => {
          setScrapeMode('local')
          setScrapeOpen(true)
        }}
        onAddChart={() => {
          setAddMode('platform')
          setCustomOpen(true)
        }}
      />

      <div className="grid min-h-0 flex-1 gap-4 xl:grid-cols-[minmax(360px,420px)_minmax(0,1fr)]">
        <ChartList
          groups={groupedCharts}
          total={charts.length}
          filtered={filteredCharts.length}
          loading={chartsQuery.isLoading}
          hasFilters={hasFilters}
          activeId={activeId}
          pendingByChart={pendingByChart}
          sourceName={chartSourceName}
          favoriteBusy={favoriteBusy}
          onSelect={setSelected}
          onToggleFavorite={(id, value) => void toggleFavorite(id, value)}
          onToggleChart={(id, value) => void toggleChart(id, value)}
          onResetFilters={resetFilters}
          onScrape={() => {
            setScrapeMode('online')
            setScrapeOpen(true)
          }}
        />

        <Card className="flex h-[70vh] min-h-[520px] min-w-0 flex-col overflow-hidden xl:h-full xl:min-h-0">
          <div className="border-b border-[color:var(--border)] px-5 py-4">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="min-w-0">
                <div className="text-[10px] tracking-[.9px] text-[color:var(--subtle)]">SNAPSHOT</div>
                <div className="mt-1 flex min-w-0 flex-wrap items-center gap-2">
                  <h2 className="truncate text-[16px] font-semibold tracking-[-.2px]">
                    {filteredCharts.length ? chart?.name || '选择榜单' : '没有匹配的榜单'}
                  </h2>
                  {chart && !chart.enabled ? <Badge tone="bad">已停用</Badge> : null}
                </div>
                <div className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-[10px] text-[color:var(--subtle)]">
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
              <div className="flex shrink-0 items-center gap-1.5">
                {activeInfo?.pageUrl ? (
                  <Button size="icon-sm" variant="ghost" asChild title="打开榜单页面">
                    <a href={activeInfo.pageUrl} target="_blank" rel="noreferrer" aria-label="打开榜单页面">
                      <ExternalLink className="size-3.5" />
                    </a>
                  </Button>
                ) : null}
                <Button size="icon-sm" variant="ghost" disabled={!chart} onClick={openMaintain} title="维护榜单" aria-label="维护榜单">
                  <Settings2 className="size-3.5" />
                </Button>
                <Button size="sm" variant="outline" disabled={!chart} onClick={() => setInboxOpen(true)}>
                  <Inbox className="mr-1 size-3.5" /> 待入库 {pendingByChart[activeId] || 0}
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!snapshot || importing}
                  onClick={() => void importChart()}
                  title="把最新快照的前 20 条加入待入库"
                >
                  加入待入库
                </Button>
                <div className="relative w-[94px]">
                  <Input
                    type="number"
                    min={1}
                    max={200}
                    step={1}
                    inputMode="numeric"
                    aria-label="抓取数量"
                    title="抓取条数，支持 1–200，默认 50"
                    value={fetchLimit || ''}
                    onChange={e => setFetchLimit(e.target.value === '' ? 0 : Number(e.target.value))}
                    onBlur={() => setFetchLimit(normalizedFetchLimit)}
                    className="h-8 pr-7 text-right tabular-nums"
                  />
                  <span className="pointer-events-none absolute right-2 top-1/2 -translate-y-1/2 text-[9px] text-[color:var(--subtle)]">
                    条
                  </span>
                </div>
                <Button
                  size="sm"
                  disabled={!activeId || !chart?.enabled || !!busy}
                  onClick={() => activeId && void runFetch(activeId)}
                >
                  <RefreshCw className={cn('mr-1.5 size-3.5', busy === activeId && 'animate-spin')} />
                  抓取
                </Button>
              </div>
            </div>
          </div>
          {filteredCharts.length === 0 ? (
            <div className="flex flex-1 flex-col items-center justify-center gap-4 p-8 text-center">
              <BarChart3 className="size-8 text-[color:var(--subtle)]" />
              <div>
                <div className="text-[13px] font-medium">没有符合条件的榜单</div>
                <div className="mt-1 max-w-[320px] text-[11px] leading-relaxed text-[color:var(--muted)]">
                  换一个来源或状态，也可以清除筛选后重新查看全部榜单。
                </div>
              </div>
              <Button size="sm" variant="outline" onClick={resetFilters}>
                <RotateCcw className="mr-1 size-3.5" /> 清除筛选
              </Button>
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
              <div className="grid size-16 place-items-center rounded-2xl border border-[color:var(--border)] bg-[color:var(--surface-2)]">
                <BarChart3 className="size-7 text-[color:var(--subtle)]" />
              </div>
              <div>
                <div className="text-[14px] font-medium">还没有抓取记录</div>
                <div className="mt-1 max-w-[360px] text-[11px] leading-6 text-[color:var(--muted)]">
                  点击「抓取」获取最新榜单。结果会先进入待入库，确认后再写入媒体库。
                </div>
              </div>
              <div className="flex items-center gap-2">
                <Button
                  size="sm"
                  disabled={!chart?.enabled || !!busy}
                  onClick={() => activeId && void runFetch(activeId)}
                >
                  <RefreshCw className={cn('mr-1.5 size-3.5', busy === activeId && 'animate-spin')} />
                  立即抓取
                </Button>
                <Button size="sm" variant="outline" disabled={!chart} onClick={() => setInboxOpen(true)}>
                  <Inbox className="mr-1 size-3.5" /> 查看待入库 {pendingByChart[activeId] || 0}
                </Button>
              </div>
              <div className="grid w-full max-w-[480px] grid-cols-3 gap-2 text-left">
                <div className="rounded-xl border border-[color:var(--border)] bg-[color:var(--surface-2)] p-3">
                  <div className="text-[9px] uppercase tracking-[.6px] text-[color:var(--subtle)]">来源</div>
                  <div className="mt-1 truncate text-[11px]">{activeInfo ? chartSourceName(activeInfo) : '—'}</div>
                </div>
                <div className="rounded-xl border border-[color:var(--border)] bg-[color:var(--surface-2)] p-3">
                  <div className="text-[9px] uppercase tracking-[.6px] text-[color:var(--subtle)]">类型</div>
                  <div className="mt-1 truncate text-[11px]">{kindLabel(chart?.kind)}</div>
                </div>
                <div className="rounded-xl border border-[color:var(--border)] bg-[color:var(--surface-2)] p-3">
                  <div className="text-[9px] uppercase tracking-[.6px] text-[color:var(--subtle)]">待入库</div>
                  <div className="mt-1 truncate text-[11px]">{pendingByChart[activeId] || 0} 条</div>
                </div>
              </div>
            </div>
          ) : (
            <>
              <ChartEntries
                entries={snapshot.entries || []}
                total={total}
                page={page}
                pages={pages}
                pageSize={pageSize}
                entryFilter={entryFilter}
                entryStatus={entryStatus}
                columns={chartColumns}
                onPage={setPage}
                onPageSize={setPageSize}
                onEntryFilter={setEntryFilter}
                onDetail={setDetailEntry}
                onAddInbox={e => void addInbox(e)}
              />
            </>
          )}
        </Card>
      </div>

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
        onCustom={setCustom}
        onCreate={() => void createChart()}
      />

      <ChartMaintainDialog
        open={maintainOpen}
        onOpenChange={setMaintainOpen}
        chartName={chart?.name}
        renameValue={renameValue}
        onRenameValue={setRenameValue}
        onRename={() => void renameChart()}
        onClear={() => void clearSnapshots()}
        onDelete={() => void deleteChart()}
      />

      <ChartEntryDetailDialog
        entries={detailEntries}
        index={detailIndex}
        chartName={chart?.name}
        inboxStatus={entryStatus}
        onClose={() => setDetailEntry(null)}
        onIndexChange={next => setDetailEntry(detailEntries[next] || null)}
        onAddInbox={async entry => {
          await addInbox(entry)
          setDetailEntry(null)
        }}
      />
      <ChartInboxDialog open={inboxOpen} onOpenChange={setInboxOpen} chart={chart} />
      <ScrapeDialog
        open={scrapeOpen}
        onOpenChange={setScrapeOpen}
        sources={appState?.sources || []}
        initialMode={scrapeMode}
      />
      <LinkScrapeDialog open={linkOpen} onOpenChange={setLinkOpen} />
    </div>
  )
}
