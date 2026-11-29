import * as React from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import { BarChart3, ChevronLeft, ChevronRight, Inbox, Plus, RefreshCw, Settings2, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { post } from '@/lib/api'
import { confirmAction } from '@/store/confirm'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { ApiError } from '@/components/api-error'

type Chart = {
  id: string
  name: string
  provider: string
  engine: string
  kind: string
  period?: string
  enabled: boolean
}

type Snapshot = {
  id: number
  chartId: string
  capturedAt: string
  status: string
  total: number
  error?: string
  entries?: ChartEntry[]
}

type ChartEntry = {
  rank: number
  token: string
  title?: string
  pageUrl?: string
  coverUrl?: string
  score?: number
}

type ChartInfo = { chart: Chart; latest?: Snapshot }
type LatestResponse = { ok: boolean; snapshot: Snapshot | null; total?: number }
type CatalogItem = {
  id: string
  name: string
  provider: string
  engine: string
  kind: string
  period?: string
  url: string
  description?: string
  added: boolean
}

type PlatformInfo = {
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

async function fetchJSON<T>(path: string): Promise<T> {
  const res = await fetch(path, { cache: 'no-store' })
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return res.json() as Promise<T>
}

function CoverThumb({ url, title }: { url?: string; title?: string }) {
  const [bad, setBad] = React.useState(false)
  React.useEffect(() => setBad(false), [url])
  if (!url || bad) {
    return (
      <div className="flex aspect-video w-20 items-center justify-center rounded bg-[color:var(--surface-2)] text-[color:var(--subtle)]">
        <BarChart3 className="size-4" />
      </div>
    )
  }
  return (
    <img
      src={url}
      alt={title || ''}
      loading="lazy"
      referrerPolicy="no-referrer"
      onError={() => setBad(true)}
      className="aspect-video w-20 rounded object-cover"
    />
  )
}

export function ChartsPage() {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const pageSize = 20
  const [page, setPage] = React.useState(0)
  const [selected, setSelected] = React.useState('')
  const [busy, setBusy] = React.useState('')
  const [importing, setImporting] = React.useState(false)
  const [customOpen, setCustomOpen] = React.useState(false)
  const [custom, setCustom] = React.useState({ name: '', provider: 'bilibili', period: 'all', url: '' })
  const [maintainOpen, setMaintainOpen] = React.useState(false)
  const [renameValue, setRenameValue] = React.useState('')
  const [catalogQuery, setCatalogQuery] = React.useState('')
  const [discoverOn, setDiscoverOn] = React.useState(false)
  const [platformBusy, setPlatformBusy] = React.useState('')
  const [platformLimit, setPlatformLimit] = React.useState(50)

  const chartsQuery = useQuery<{ ok: boolean; charts: ChartInfo[] }>({
    queryKey: ['charts'],
    queryFn: () => fetchJSON('/api/charts'),
    refetchInterval: 30000,
  })
  const catalog = useQuery<{ ok: boolean; items: CatalogItem[] }>({
    queryKey: ['chart-catalog', catalogQuery],
    queryFn: () => fetchJSON(`/api/chart-catalog?q=${encodeURIComponent(catalogQuery)}`),
    enabled: customOpen,
  })
  const platforms = useQuery<{ ok: boolean; platforms: PlatformInfo[]; total: number }>({
    queryKey: ['platforms', catalogQuery, platformLimit],
    queryFn: () =>
      fetchJSON(
        `/api/platforms?q=${encodeURIComponent(catalogQuery)}&offset=0&limit=${platformLimit}`,
      ),
    enabled: customOpen,
  })
  const discover = useQuery<{ ok: boolean; items: CatalogItem[]; error?: string }>({
    queryKey: ['chart-discover', catalogQuery],
    queryFn: () =>
      fetchJSON(
        `/api/chart-catalog/discover?q=${encodeURIComponent(catalogQuery)}&platform=youtube`,
      ),
    enabled: customOpen && discoverOn && catalogQuery.trim().length > 0,
    retry: false,
  })
  const charts = chartsQuery.data?.charts || []
  const activeId = selected || charts[0]?.chart.id || ''
  const chart = charts.find(c => c.chart.id === activeId)?.chart

  React.useEffect(() => {
    setPage(0)
  }, [activeId])

  const latestQuery = useQuery<LatestResponse>({
    queryKey: ['chart-latest', activeId, page],
    queryFn: () =>
      fetchJSON(
        `/api/charts/${encodeURIComponent(activeId)}/latest?offset=${page * pageSize}&limit=${pageSize}`,
      ),
    enabled: !!activeId,
  })
  const snapshot = latestQuery.data?.snapshot
  const total = latestQuery.data?.total ?? snapshot?.total ?? 0
  const pages = Math.max(1, Math.ceil(total / pageSize))

  React.useEffect(() => {
    if (page > 0 && page >= pages) setPage(Math.max(0, pages - 1))
  }, [page, pages])

  const runFetch = async (id: string) => {
    setBusy(id)
    try {
      const r = await post<{ ok: boolean; unchanged?: boolean; error?: string; snapshot?: Snapshot }>(
        `/api/charts/${encodeURIComponent(id)}/fetch`,
        { limit: 50 },
      )
      if (!r.ok) throw new Error(r.error || '抓取失败')
      toast.success(r.unchanged ? '榜单没有变化' : `已抓取 ${r.snapshot?.total || 0} 条`)
      setPage(0)
      await qc.invalidateQueries({ queryKey: ['charts'] })
      await qc.invalidateQueries({ queryKey: ['chart-latest', id] })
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
      const r = await post<{ ok: boolean; added?: number; updated?: number; skipped?: number; error?: string }>(
        `/api/charts/${encodeURIComponent(activeId)}/import`,
        { limit: 20 },
      )
      if (!r.ok) throw new Error(r.error || '导入失败')
      toast.success(`已导入：新增 ${r.added || 0}，更新 ${r.updated || 0}，跳过 ${r.skipped || 0}`)
      await qc.invalidateQueries({ queryKey: ['state'] })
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

  const addInbox = async (entry: ChartEntry) => {
    try {
      const r = await post<{ ok: boolean; error?: string }>(
        `/api/charts/${encodeURIComponent(activeId)}/inbox`,
        { token: entry.token },
      )
      if (!r.ok) throw new Error(r.error || '加入收件箱失败')
      toast.success('已加入收件箱')
      await qc.invalidateQueries({ queryKey: ['state'] })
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

  const addCatalog = async (item: CatalogItem) => {
    try {
      const r = await post<{ ok: boolean; chart?: Chart; error?: string }>('/api/charts', {
        id: item.id,
        name: item.name,
        provider: item.provider,
        engine: item.engine,
        kind: item.kind,
        period: item.period || '',
        url: item.url,
      })
      if (!r.ok || !r.chart) throw new Error(r.error || '添加失败')
      setSelected(r.chart.id)
      setCustomOpen(false)
      setCatalogQuery('')
      setDiscoverOn(false)
      await qc.invalidateQueries({ queryKey: ['charts'] })
      await qc.invalidateQueries({ queryKey: ['chart-catalog'] })
      await qc.invalidateQueries({ queryKey: ['chart-discover'] })
      toast.success('榜单已添加')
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
      await qc.invalidateQueries({ queryKey: ['chart-catalog'] })
      await qc.invalidateQueries({ queryKey: ['chart-discover'] })
      const first = r.charts?.[0]?.chart.id
      if (p.mode === 'chart' && first) setSelected(first)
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
        url: custom.provider === 'ytdlp' ? custom.url : '',
      })
      if (!r.ok || !r.chart) throw new Error(r.error || '创建失败')
      setSelected(r.chart.id)
      setCustomOpen(false)
      setCustom({ name: '', provider: 'bilibili', period: 'all', url: '' })
      await qc.invalidateQueries({ queryKey: ['charts'] })
      toast.success('榜单已添加')
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  return (
    <div className="grid gap-4 lg:grid-cols-[300px_1fr]">
      <Card className="overflow-hidden">
        <div className="flex items-center justify-between border-b border-[color:var(--border)] px-4 py-3">
          <div>
            <div className="text-[10px] tracking-[.9px] text-[color:var(--subtle)]">CHARTS</div>
            <div className="mt-0.5 text-[13px] font-semibold">热门榜单</div>
          </div>
          <Button size="sm" variant="ghost" onClick={() => setCustomOpen(v => !v)}>
            <Plus className="mr-1 size-3.5" />
            自定义
          </Button>
        </div>
        {customOpen ? (
          <div className="space-y-2 border-b border-[color:var(--border)] p-3">
            <input
              value={catalogQuery}
              onChange={e => {
                setCatalogQuery(e.target.value)
                setDiscoverOn(false)
                setPlatformLimit(50)
              }}
              placeholder="搜索支持的平台/榜单，如 B站、动画、YouTube"
              autoFocus
              className="h-8 w-full rounded border border-[color:var(--border)] bg-transparent px-2 text-[11px] outline-none"
            />
            <Button
              size="sm"
              variant="outline"
              className="w-full"
              disabled={!catalogQuery.trim() || discover.isFetching}
              onClick={() => setDiscoverOn(true)}
            >
              {discover.isFetching ? '搜索网络中…' : '在线搜索 YouTube 频道'}
            </Button>
            <div className="max-h-60 space-y-1 overflow-auto border-t border-[color:var(--border)] pt-2">
              <div className="flex items-center justify-between">
                <div className="text-[9px] uppercase tracking-[.7px] text-[color:var(--subtle)]">平台</div>
                <div className="text-[9px] text-[color:var(--subtle)]">
                  {platforms.data ? `${platforms.data.platforms.length}/${platforms.data.total}` : ''}
                </div>
              </div>
              {platforms.isLoading ? (
                <div className="p-2 text-[10px] text-[color:var(--subtle)]">加载平台…</div>
              ) : (platforms.data?.platforms || []).length === 0 ? (
                <div className="p-2 text-[10px] text-[color:var(--subtle)]">没有匹配的平台</div>
              ) : (
                <>
                  {(platforms.data?.platforms || []).map(p => (
                    <div
                      key={p.id}
                      className="flex items-center gap-1 rounded px-1.5 py-1 hover:bg-[color:var(--surface-2)]"
                    >
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-1">
                          {p.featured ? <Badge tone="new">推荐</Badge> : null}
                          <span className="truncate text-[11px]">{p.name}</span>
                          <Badge tone={p.mode === 'chart' ? 'muted' : 'default'}>
                            {p.mode === 'chart' ? '榜单' : '单链接'}
                          </Badge>
                          {p.installed ? (
                            <Badge tone="ok">{p.mode === 'chart' ? '已引入' : '链接已启用'}</Badge>
                          ) : p.configured ? (
                            <Badge tone="muted">已配置</Badge>
                          ) : null}
                          {p.auth === 'required' ? <Badge tone="bad">需登录</Badge> : null}
                        </div>
                        <div className="truncate text-[9px] text-[color:var(--subtle)]">
                          {p.mode === 'chart'
                            ? `默认 ${p.defaultCharts?.length || 0} 个榜单`
                            : '无榜单，直接粘贴链接'}
                          {p.chartCount ? ` · 当前 ${p.chartCount} 个` : ''}
                        </div>
                      </div>
                      {p.mode === 'link' ? (
                        p.installed ? (
                          <Button size="sm" variant="outline" onClick={() => navigate('/inbox')}>
                            粘贴链接
                          </Button>
                        ) : (
                          <Button
                            size="sm"
                            variant="outline"
                            disabled={platformBusy === p.id}
                            onClick={() => void installPlatform(p)}
                          >
                            {platformBusy === p.id ? '启用中…' : '启用链接'}
                          </Button>
                        )
                      ) : (
                        <Button
                          size="sm"
                          variant={p.installed ? 'ghost' : 'outline'}
                          disabled={p.installed || platformBusy === p.id}
                          onClick={() => void installPlatform(p)}
                        >
                          {p.installed ? '已引入' : platformBusy === p.id ? '引入中…' : '引入榜单'}
                        </Button>
                      )}
                    </div>
                  ))}
                  {(platforms.data?.platforms.length || 0) < (platforms.data?.total || 0) ? (
                    <div className="flex gap-1">
                      <Button
                        size="sm"
                        variant="ghost"
                        className="flex-1"
                        onClick={() => setPlatformLimit(v => v + 100)}
                      >
                        加载更多
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => setPlatformLimit(platforms.data?.total || 2000)}
                      >
                        全部
                      </Button>
                    </div>
                  ) : null}
                </>
              )}
            </div>

            <div className="max-h-56 space-y-1 overflow-auto border-t border-[color:var(--border)] pt-2">
              <div className="text-[9px] uppercase tracking-[.7px] text-[color:var(--subtle)]">
                榜单目录
              </div>
              {catalog.isLoading ? (
                <div className="p-2 text-[10px] text-[color:var(--subtle)]">搜索中…</div>
              ) : (catalog.data?.items || []).length === 0 ? (
                <div className="p-2 text-[10px] text-[color:var(--subtle)]">没有匹配的榜单</div>
              ) : (
                (catalog.data?.items || []).map(item => (
                  <div
                    key={item.id}
                    className="flex items-center gap-1 rounded px-1.5 py-1 hover:bg-[color:var(--surface-2)]"
                  >
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-[11px]">{item.name}</div>
                      <div className="truncate text-[9px] text-[color:var(--subtle)]">
                        {item.provider} · {item.kind}
                        {item.period ? ` · ${item.period}` : ''}
                      </div>
                    </div>
                    <Button
                      size="sm"
                      variant={item.added ? 'ghost' : 'outline'}
                      disabled={item.added}
                      onClick={() => void addCatalog(item)}
                    >
                      {item.added ? '已添加' : '添加'}
                    </Button>
                  </div>
                ))
              )}
            </div>
            {discoverOn ? (
              <div className="space-y-1 border-t border-[color:var(--border)] pt-2">
                <div className="text-[9px] uppercase tracking-[.7px] text-[color:var(--subtle)]">
                  在线发现 · YouTube 频道
                </div>
                {discover.isFetching ? (
                  <div className="p-2 text-[10px] text-[color:var(--subtle)]">搜索网络中…</div>
                ) : discover.error ? (
                  <div className="p-2 text-[10px] text-[color:var(--danger)]">
                    {(discover.error as Error).message}
                  </div>
                ) : (discover.data?.items || []).length === 0 ? (
                  <div className="p-2 text-[10px] text-[color:var(--subtle)]">没有找到频道</div>
                ) : (
                  (discover.data?.items || []).map(item => (
                    <div
                      key={item.id}
                      className="flex items-center gap-1 rounded px-1.5 py-1 hover:bg-[color:var(--surface-2)]"
                    >
                      <div className="min-w-0 flex-1">
                        <div className="truncate text-[11px]">{item.name}</div>
                        <div className="truncate text-[9px] text-[color:var(--subtle)]">
                          {item.description || item.provider}
                        </div>
                      </div>
                      <Button
                        size="sm"
                        variant={item.added ? 'ghost' : 'outline'}
                        disabled={item.added}
                        onClick={() => void addCatalog(item)}
                      >
                        {item.added ? '已添加' : '添加'}
                      </Button>
                    </div>
                  ))
                )}
              </div>
            ) : null}
            <details className="pt-1">
              <summary className="cursor-pointer text-[10px] text-[color:var(--subtle)]">
                没有找到？手动添加自定义 URL
              </summary>
              <div className="mt-2 space-y-2">
                <input
                  value={custom.name}
                  onChange={e => setCustom(c => ({ ...c, name: e.target.value }))}
                  placeholder="榜单名称"
                  className="h-8 w-full rounded border border-[color:var(--border)] bg-transparent px-2 text-[11px] outline-none"
                />
                <select
                  value={custom.provider}
                  onChange={e => setCustom(c => ({ ...c, provider: e.target.value }))}
                  className="h-8 w-full rounded border border-[color:var(--border)] bg-[color:var(--surface)] px-2 text-[11px] outline-none"
                >
                  <option value="bilibili">Bilibili 排行榜</option>
                  <option value="ytdlp">yt-dlp 列表 URL</option>
                </select>
                {custom.provider === 'bilibili' ? (
                  <select
                    value={custom.period}
                    onChange={e => setCustom(c => ({ ...c, period: e.target.value }))}
                    className="h-8 w-full rounded border border-[color:var(--border)] bg-[color:var(--surface)] px-2 text-[11px] outline-none"
                  >
                    <option value="all">全站榜</option>
                    <option value="origin">原创榜</option>
                  </select>
                ) : (
                  <input
                    value={custom.url}
                    onChange={e => setCustom(c => ({ ...c, url: e.target.value }))}
                    placeholder="https://... 列表/频道 URL"
                    className="h-8 w-full rounded border border-[color:var(--border)] bg-transparent px-2 text-[11px] outline-none"
                  />
                )}
                <Button size="sm" className="w-full" onClick={() => void createChart()}>
                  添加榜单
                </Button>
              </div>
            </details>
          </div>
        ) : null}
        <div className="max-h-[62vh] overflow-auto p-2">
          {chartsQuery.isLoading ? (
            <div className="space-y-2 p-2">
              <Skeleton className="h-10" />
              <Skeleton className="h-10" />
            </div>
          ) : charts.length === 0 ? (
            <div className="p-4 text-[11px] text-[color:var(--muted)]">还没有可用榜单</div>
          ) : (
            charts.map(info => {
              const active = info.chart.id === activeId
              return (
                <div
                  key={info.chart.id}
                  className={cn(
                    'mb-1 flex items-center gap-1 rounded-md px-1.5 py-1.5 transition-colors',
                    active ? 'bg-[color:var(--surface-2)]' : 'hover:bg-[color:var(--surface-2)]',
                  )}
                >
                  <button
                    type="button"
                    onClick={() => setSelected(info.chart.id)}
                    className="min-w-0 flex-1 text-left"
                  >
                    <span
                      className={cn(
                        'block truncate text-[12px] font-medium',
                        info.chart.enabled ? 'text-[color:var(--text)]' : 'text-[color:var(--subtle)]',
                      )}
                    >
                      {info.chart.name}
                    </span>
                    <span className="block truncate text-[9px] text-[color:var(--subtle)]">
                      {info.chart.provider} · {info.chart.kind}
                      {info.latest ? ` · ${info.latest.total} 条` : ''}
                    </span>
                  </button>
                  <Badge tone={info.latest?.status === 'ok' ? 'ok' : info.latest ? 'bad' : 'muted'}>
                    {info.latest?.status || '未抓取'}
                  </Badge>
                  <Switch
                    checked={info.chart.enabled}
                    onCheckedChange={v => void toggleChart(info.chart.id, v === true)}
                    aria-label="启用榜单"
                  />
                </div>
              )
            })
          )}
        </div>
      </Card>

      <Card className="min-w-0 overflow-hidden">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[color:var(--border)] px-4 py-3">
          <div>
            <div className="text-[10px] tracking-[.9px] text-[color:var(--subtle)]">SNAPSHOT</div>
            <div className="mt-0.5 flex items-center gap-2 text-[13px] font-semibold">
              {chart?.name || '榜单'}
              {snapshot ? <Badge tone="muted">{snapshot.capturedAt}</Badge> : null}
              {chart && !chart.enabled ? <Badge tone="bad">已停用</Badge> : null}
            </div>
          </div>
          <div className="flex items-center gap-2">
            <Button size="sm" variant="ghost" disabled={!chart} onClick={openMaintain}>
              <Settings2 className="mr-1 size-3.5" />
              维护
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={!snapshot || importing}
              onClick={() => void importChart()}
            >
              导入前 20 条
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={!activeId || !chart?.enabled || !!busy}
              onClick={() => activeId && void runFetch(activeId)}
            >
              <RefreshCw className={cn('mr-1.5 size-3.5', busy === activeId && 'animate-spin')} />
              抓取
            </Button>
          </div>
        </div>
        {latestQuery.isLoading ? (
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
          <div className="flex flex-col items-center gap-2 px-4 py-16 text-center text-[11px] text-[color:var(--muted)]">
            <BarChart3 className="size-8 text-[color:var(--subtle)]" />
            这个榜单还没有快照，点右上角“抓取”。
          </div>
        ) : (
          <>
            <div className="max-h-[62vh] overflow-auto">
              <table className="w-full text-left text-[11px]">
                <thead className="sticky top-0 bg-[color:var(--surface)] text-[9px] uppercase tracking-[.8px] text-[color:var(--subtle)]">
                  <tr>
                    <th className="w-14 px-3 py-2">#</th>
                    <th className="w-24 px-2 py-2">封面</th>
                    <th className="px-2 py-2">标题</th>
                    <th className="px-2 py-2">token</th>
                    <th className="w-24 px-2 py-2 text-right">热度</th>
                    <th className="w-12 px-3 py-2" />
                  </tr>
                </thead>
                <tbody>
                  {(snapshot.entries || []).map(e => (
                    <tr key={`${e.rank}-${e.token}`} className="border-t border-[color:var(--border)]">
                      <td className="px-3 py-2 tabular-nums text-[color:var(--subtle)]">{e.rank}</td>
                      <td className="px-2 py-1.5">
                        <CoverThumb url={e.coverUrl} title={e.title} />
                      </td>
                      <td className="max-w-0 truncate px-2 py-2">
                        {e.pageUrl ? (
                          <a className="hover:underline" href={e.pageUrl} target="_blank" rel="noreferrer">
                            {e.title || e.token}
                          </a>
                        ) : (
                          e.title || e.token
                        )}
                      </td>
                      <td className="max-w-[200px] truncate px-2 py-2 font-mono text-[10px] text-[color:var(--muted)]">
                        {e.token}
                      </td>
                      <td className="px-2 py-2 text-right tabular-nums text-[color:var(--muted)]">
                        {e.score ? Math.round(e.score).toLocaleString() : '—'}
                      </td>
                      <td className="px-3 py-2 text-right">
                        <Button
                          size="icon"
                          variant="ghost"
                          title="加入收件箱"
                          onClick={() => void addInbox(e)}
                        >
                          <Inbox className="size-3.5" />
                        </Button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="flex items-center justify-between border-t border-[color:var(--border)] px-3 py-2 text-[10px] text-[color:var(--muted)]">
              <span>
                共 {total} 条 · 第 {page + 1}/{pages} 页
              </span>
              <div className="flex items-center gap-1">
                <Button size="sm" variant="ghost" disabled={page <= 0} onClick={() => setPage(p => p - 1)}>
                  <ChevronLeft className="size-3.5" />
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={page + 1 >= pages}
                  onClick={() => setPage(p => p + 1)}
                >
                  <ChevronRight className="size-3.5" />
                </Button>
              </div>
            </div>
          </>
        )}
      </Card>

      <Dialog open={maintainOpen} onOpenChange={setMaintainOpen}>
        <DialogContent
          title={`维护榜单 · ${chart?.name || ''}`}
          description="改名、清空历史或删除榜单；删除内置榜单会同时停止自动恢复。"
          className="w-[min(520px,calc(100vw-32px))]"
        >
          <div className="space-y-4 p-4">
            <div className="space-y-1.5">
              <div className="text-[10px] text-[color:var(--subtle)]">名称</div>
              <div className="flex items-center gap-2">
                <input
                  value={renameValue}
                  onChange={e => setRenameValue(e.target.value)}
                  className="h-9 flex-1 rounded border border-[color:var(--border)] bg-transparent px-2 text-[12px] outline-none"
                />
                <Button size="sm" onClick={() => void renameChart()} disabled={!renameValue.trim()}>
                  保存
                </Button>
              </div>
            </div>
            <div className="rounded-md border border-[color:var(--border)] p-3">
              <div className="text-[11px] font-medium">清空历史快照</div>
              <div className="mt-1 text-[10px] text-[color:var(--muted)]">
                保留榜单定义，删除全部已抓取快照和条目。
              </div>
              <Button className="mt-2" size="sm" variant="outline" onClick={() => void clearSnapshots()}>
                清空历史
              </Button>
            </div>
            <div className="rounded-md border border-[color:color-mix(in_srgb,var(--danger)_35%,var(--border))] p-3">
              <div className="text-[11px] font-medium text-[color:var(--danger)]">删除榜单</div>
              <div className="mt-1 text-[10px] text-[color:var(--muted)]">
                从榜单页移除，并删除全部快照；内置榜单下次启动不会恢复。
              </div>
              <Button className="mt-2" size="sm" variant="danger" onClick={() => void deleteChart()}>
                <Trash2 className="mr-1 size-3.5" />
                删除榜单
              </Button>
            </div>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  )
}
