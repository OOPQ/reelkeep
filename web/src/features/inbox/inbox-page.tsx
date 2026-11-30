import * as React from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useSearchParams } from 'react-router-dom'
import { CheckCircle2, Eye, Inbox, Link2, Plus, RefreshCw, RotateCcw, ShieldCheck, Trash2 } from 'lucide-react'
import type { LinkCandidate } from '@/types'
import type { ChartInfo } from '@/features/charts/types'
import { post } from '@/lib/api'
import { formatBytes } from '@/lib/utils'
import { ColumnResizeHandle, useResizableColumns } from '@/lib/resizable-columns'
import { toast } from 'sonner'
import { LinkScrapeDialog } from '@/features/acquire/scrape-dialog'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Badge } from '@/components/ui/badge'
import { CoverImage } from '@/components/cover-image'
import { Select } from '@/components/ui/select'
import { INBOX_STATUS_LABEL, inboxStatusTone } from './inbox-status'
import { InboxDetailDialog } from './inbox-detail-dialog'

type StatusFilter = 'active' | 'pending' | 'queued' | 'failed' | 'ignored'

const INBOX_COLUMNS_KEY = 'pektino.inbox.columns.v1'
const INBOX_COLUMN_DEFAULTS = { select: 40, cover: 112, chart: 160, status: 100, info: 120, actions: 120 }
const INBOX_COLUMN_MINS = { select: 36, cover: 72, chart: 100, status: 78, info: 84, actions: 96 }
const INBOX_COLUMN_MAXS = { select: 64, cover: 400, chart: 320, status: 200, info: 240, actions: 220 }

const STATUS_TABS: Array<{ key: StatusFilter; label: string }> = [
  { key: 'active', label: '未入库' },
  { key: 'pending', label: '待入库' },
  { key: 'queued', label: '解析中' },
  { key: 'failed', label: '失败' },
  { key: 'ignored', label: '已忽略' },
]

function matchesStatus(item: LinkCandidate, filter: StatusFilter) {
  if (filter === 'active') return item.status === 'pending' || item.status === 'queued' || item.status === 'failed'
  return item.status === filter
}

export function InboxPage() {
  const qc = useQueryClient()
  const [searchParams, setSearchParams] = useSearchParams()
  const chartFilter = searchParams.get('chart') || ''
  const [statusFilter, setStatusFilter] = React.useState<StatusFilter>('active')
  const [queryText, setQueryText] = React.useState('')
  const [dialogOpen, setDialogOpen] = React.useState(false)
  const [selected, setSelected] = React.useState<Set<number>>(new Set())
  const [detailId, setDetailId] = React.useState<number | null>(null)
  const [busy, setBusy] = React.useState('')
  const inboxColumns = useResizableColumns(INBOX_COLUMNS_KEY, INBOX_COLUMN_DEFAULTS, {
    min: INBOX_COLUMN_MINS,
    max: INBOX_COLUMN_MAXS,
  })

  const query = useQuery<{ ok: boolean; items: LinkCandidate[] }>({
    queryKey: ['inbox', chartFilter],
    queryFn: async () => {
      const suffix = chartFilter ? `&chartId=${encodeURIComponent(chartFilter)}` : ''
      const res = await fetch(`/api/inbox?limit=500${suffix}`, { cache: 'no-store' })
      if (!res.ok) throw new Error('读取待入库失败')
      return res.json()
    },
    refetchInterval: q => (q.state.data?.items || []).some(i => i.status === 'queued') ? 2500 : false,
  })
  const chartsQuery = useQuery<{ ok: boolean; charts: ChartInfo[] }>({
    queryKey: ['charts'],
    queryFn: async () => {
      const res = await fetch('/api/charts', { cache: 'no-store' })
      if (!res.ok) throw new Error('读取榜单失败')
      return res.json()
    },
  })
  const chartCounts = useQuery<{ ok: boolean; counts: Record<string, number> }>({
    queryKey: ['inbox-counts'],
    queryFn: async () => {
      const res = await fetch('/api/inbox/chart-counts', { cache: 'no-store' })
      if (!res.ok) throw new Error('读取榜单计数失败')
      return res.json()
    },
  })
  const charts = chartsQuery.data?.charts || []
  const chartName = (id?: string) => charts.find(c => c.chart.id === id)?.chart.name || id || '未关联榜单'
  const allItems = (query.data?.items || []).filter(i => i.status !== 'added')
  const text = queryText.trim().toLowerCase()
  const filtered = allItems.filter(item => matchesStatus(item, statusFilter) && (
    !text ||
    (item.title || '').toLowerCase().includes(text) ||
    (item.url || '').toLowerCase().includes(text) ||
    (item.pageUrl || '').toLowerCase().includes(text) ||
    (item.source || '').toLowerCase().includes(text) ||
    (item.chartKey || '').toLowerCase().includes(text)
  ))
  const detailItem = detailId === null ? null : filtered.find(i => i.id === detailId) || null

  React.useEffect(() => {
    setSelected(prev => {
      const allowed = new Set(filtered.map(i => i.id))
      const next = new Set([...prev].filter(id => allowed.has(id)))
      return next.size === prev.size ? prev : next
    })
  }, [filtered])

  const setChart = (id: string) => {
    setSearchParams(prev => {
      const next = new URLSearchParams(prev)
      if (id) next.set('chart', id)
      else next.delete('chart')
      return next
    }, { replace: true })
    setSelected(new Set())
    setDetailId(null)
  }

  const reload = () => Promise.all([
    qc.invalidateQueries({ queryKey: ['inbox'] }),
    qc.invalidateQueries({ queryKey: ['chart-inbox'] }),
    qc.invalidateQueries({ queryKey: ['chart-status'] }),
    qc.invalidateQueries({ queryKey: ['inbox-counts'] }),
    qc.invalidateQueries({ queryKey: ['charts'] }),
    qc.invalidateQueries({ queryKey: ['state'] }),
  ])

  const toggle = (id: number, checked: boolean) => {
    setSelected(prev => {
      const next = new Set(prev)
      if (checked) next.add(id)
      else next.delete(id)
      return next
    })
  }

  const setStatus = async (ids: number[], status: LinkCandidate['status']) => {
    if (!ids.length) return
    setBusy('status')
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/inbox/status', { ids, status })
      if (!r.ok) throw new Error(r.error || '更新失败')
      setSelected(new Set())
      await reload()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const applyItems = async (candidateItems: LinkCandidate[]) => {
    const ids = candidateItems.filter(i => i.status === 'pending').map(i => i.id)
    if (!ids.length) {
      toast.info('没有可入库的待确认项，请先解析')
      return
    }
    setBusy('apply')
    try {
      const r = await post<{
        ok: boolean
        applied?: number
        skipped?: number
        failed?: number
        needsResolve?: number[]
        error?: string
      }>('/api/inbox/apply', { ids })
      if (!r.ok) throw new Error(r.error || '入库失败')
      if (r.needsResolve?.length) toast.info(`${r.needsResolve.length} 条需要先解析，未入库`)
      toast.success(`已入库 ${r.applied || 0} 条，跳过 ${r.skipped || 0} 条`)
      setSelected(new Set())
      await reload()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const resolveItem = async (candidate: LinkCandidate) => {
    const url = candidate.url || candidate.pageUrl
    if (!url) {
      toast.error('没有可解析的地址')
      return
    }
    setBusy(`resolve-${candidate.id}`)
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/scrape', { urls: [url] })
      if (!r.ok) throw new Error(r.error || '提交失败')
      toast.success('已开始解析，完成后回到待入库确认')
      await reload()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const remove = async (ids: number[]) => {
    if (!ids.length) return
    setBusy('delete')
    try {
      const r = await fetch('/api/inbox/items', {
        method: 'DELETE',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ids }),
      }).then(x => x.json()) as { ok: boolean; error?: string }
      if (!r.ok) throw new Error(r.error || '删除失败')
      setSelected(new Set())
      await reload()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const selectedItems = filtered.filter(i => selected.has(i.id))
  const allSelected = filtered.length > 0 && selected.size === filtered.length
  const countFor = (key: StatusFilter) => allItems.filter(i => matchesStatus(i, key)).length

  return (
    <div className="space-y-3 p-4">
      <div className="flex flex-wrap items-start gap-3 rounded-[var(--radius-card)] border border-[color:var(--border)] bg-[color:var(--surface)] px-3.5 py-3">
        <div className="flex min-w-0 items-start gap-2.5">
          <span className="grid size-9 shrink-0 place-items-center rounded-xl border border-[color:var(--border)] bg-[color:var(--surface-2)] text-[color:var(--primary-2)]"><Inbox className="size-4" /></span>
          <div>
            <div className="text-[12px] font-medium">待入库</div>
            <div className="mt-0.5 text-[9.5px] text-[color:var(--subtle)]">
              按榜单筛选、逐项查看或批量入库；确认后才写入台账。
            </div>
          </div>
        </div>
        <div className="ml-auto flex items-center gap-1.5">
          <Button size="sm" variant="outline" onClick={() => setDialogOpen(true)}><Plus className="size-3.5" /> 添加链接</Button>
          <Button size="sm" variant="ghost" onClick={() => void reload()} disabled={query.isFetching}>
            <RefreshCw className={`size-3.5 ${query.isFetching ? 'animate-spin' : ''}`} /> 刷新
          </Button>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2 rounded-[var(--radius-card)] border border-[color:var(--border)] bg-[color:var(--surface)] px-3 py-2">
        <Select
          value={chartFilter || 'all'}
          onValueChange={value => setChart(value === 'all' ? '' : value)}
          aria-label="按榜单筛选"
          options={[
            { value: 'all', label: '全部榜单' },
            ...charts.map(info => ({
              value: info.chart.id,
              label: `${info.chart.name}${chartCounts.data?.counts?.[info.chart.id] ? `（${chartCounts.data.counts[info.chart.id]}）` : ''}`,
            })),
            ...(chartFilter && !charts.some(info => info.chart.id === chartFilter)
              ? [{ value: chartFilter, label: `未知榜单（${chartFilter}）` }]
              : []),
          ]}
          className="h-8 w-[240px]"
        />
        <div className="flex flex-wrap items-center gap-1">
          {STATUS_TABS.map(tab => (
            <button
              key={tab.key}
              type="button"
              onClick={() => setStatusFilter(tab.key)}
              className={`rounded-full border px-2.5 py-1 text-[10px] ${statusFilter === tab.key ? 'border-[color:var(--primary)] bg-[color:var(--primary)] text-[color:var(--background)]' : 'border-[color:var(--border)] text-[color:var(--muted)] hover:bg-[color:var(--surface-2)]'}`}
            >
              {tab.label} {countFor(tab.key)}
            </button>
          ))}
        </div>
        <div className="relative ml-auto">
          <input
            value={queryText}
            onChange={e => setQueryText(e.target.value)}
            placeholder="搜索标题、来源、链接"
            className="h-8 w-[190px] rounded border border-[color:var(--border)] bg-transparent px-2 text-[11px] outline-none"
          />
        </div>
      </div>

      {filtered.length > 0 ? (
        <div className="flex flex-wrap items-center gap-2 rounded-[var(--radius-card)] border border-[color:var(--border)] bg-[color:var(--surface)] px-3 py-2 text-[9.5px]">
          <Checkbox
            checked={allSelected}
            onCheckedChange={v => setSelected(v === true ? new Set(filtered.map(i => i.id)) : new Set())}
            aria-label="选择全部待入库项"
          />
          <span className="text-[color:var(--subtle)]">已选 {selectedItems.length} / {filtered.length}</span>
          {selectedItems.length ? (
            <>
              <Button size="sm" className="h-7 px-2 text-[10px]" onClick={() => void applyItems(selectedItems)} disabled={busy === 'apply'}>入库选中</Button>
              <Button size="sm" variant="ghost" className="h-7 px-2 text-[10px]" onClick={() => void setStatus(selectedItems.map(i => i.id), 'pending')} disabled={busy === 'status'}>恢复待确认</Button>
              <Button size="sm" variant="ghost" className="h-7 px-2 text-[10px]" onClick={() => void setStatus(selectedItems.map(i => i.id), 'ignored')} disabled={busy === 'status'}><ShieldCheck className="size-3" /> 忽略</Button>
              <Button size="sm" variant="ghost" className="h-7 px-2 text-[10px] text-[color:var(--danger)]" onClick={() => void remove(selectedItems.map(i => i.id))} disabled={busy === 'delete'}><Trash2 className="size-3" /> 删除</Button>
            </>
          ) : null}
        </div>
      ) : null}

      {query.isLoading ? (
        <div className="py-16 text-center text-[11px] text-[color:var(--subtle)]">读取待入库…</div>
      ) : query.isError ? (
        <div className="py-16 text-center text-[11px] text-[color:var(--danger)]">{(query.error as Error).message}</div>
      ) : filtered.length === 0 ? (
        <Card className="p-10 text-center">
          <Inbox className="mx-auto size-7 text-[color:var(--subtle)]" />
          <div className="mt-2 text-[12px] font-medium">没有符合条件的待入库项</div>
          <div className="mt-1 text-[10px] text-[color:var(--subtle)]">换一个榜单或状态筛选试试。</div>
        </Card>
      ) : (
        <div className="overflow-hidden rounded-[var(--radius-card)] border border-[color:var(--border)] bg-[color:var(--surface)]">
          <div className="max-h-[calc(100vh-300px)] overflow-auto">
            <table
              className="w-full table-fixed text-left text-[11px]"
              style={{ minWidth: Object.values(inboxColumns.widths).reduce((sum, width) => sum + width, 0) + 240 }}
            >
              <colgroup>
                <col style={{ width: inboxColumns.widths.select }} />
                <col style={{ width: inboxColumns.widths.cover }} />
                <col />
                <col style={{ width: inboxColumns.widths.chart }} />
                <col style={{ width: inboxColumns.widths.status }} />
                <col style={{ width: inboxColumns.widths.info }} />
                <col style={{ width: inboxColumns.widths.actions }} />
              </colgroup>
              <thead className="sticky top-0 z-10 border-b border-[color:var(--border)] bg-[color:var(--surface)] text-[9px] uppercase tracking-[.7px] text-[color:var(--subtle)]">
                <tr>
                  <th className="relative px-2 py-2">
                    <ColumnResizeHandle
                      label="选择"
                      active={inboxColumns.resizing === 'select'}
                      onResize={event => inboxColumns.startResize('select', event)}
                      onReset={() => inboxColumns.resetColumn('select')}
                    />
                  </th>
                  <th className="relative px-2 py-2">
                    封面
                    <ColumnResizeHandle
                      label="封面"
                      active={inboxColumns.resizing === 'cover'}
                      onResize={event => inboxColumns.startResize('cover', event)}
                      onReset={() => inboxColumns.resetColumn('cover')}
                    />
                  </th>
                  <th className="px-2 py-2">标题 / 来源</th>
                  <th className="relative px-2 py-2">
                    榜单
                    <ColumnResizeHandle
                      label="榜单"
                      active={inboxColumns.resizing === 'chart'}
                      onResize={event => inboxColumns.startResize('chart', event)}
                      onReset={() => inboxColumns.resetColumn('chart')}
                    />
                  </th>
                  <th className="relative px-2 py-2">
                    状态
                    <ColumnResizeHandle
                      label="状态"
                      active={inboxColumns.resizing === 'status'}
                      onResize={event => inboxColumns.startResize('status', event)}
                      onReset={() => inboxColumns.resetColumn('status')}
                    />
                  </th>
                  <th className="relative px-2 py-2">
                    信息
                    <ColumnResizeHandle
                      label="信息"
                      active={inboxColumns.resizing === 'info'}
                      onResize={event => inboxColumns.startResize('info', event)}
                      onReset={() => inboxColumns.resetColumn('info')}
                    />
                  </th>
                  <th className="relative px-2 py-2 text-right">
                    操作
                    <ColumnResizeHandle
                      label="操作"
                      active={inboxColumns.resizing === 'actions'}
                      onResize={event => inboxColumns.startResize('actions', event)}
                      onReset={() => inboxColumns.resetColumn('actions')}
                    />
                  </th>
                </tr>
              </thead>
              <tbody>
                {filtered.map(item => {
                  const checked = selected.has(item.id)
                  return (
                    <tr
                      key={item.id}
                      className={`cursor-pointer border-b border-[color:var(--border)] last:border-0 hover:bg-[color:var(--surface-2)] ${checked ? 'bg-[color:color-mix(in_srgb,var(--primary)_5%,transparent)]' : ''}`}
                      onClick={() => setDetailId(item.id)}
                    >
                      <td className="px-2 py-2 align-top" onClick={e => e.stopPropagation()}>
                        <Checkbox checked={checked} onCheckedChange={v => toggle(item.id, v === true)} aria-label={`选择 ${item.title || item.url}`} />
                      </td>
                      <td className="px-2 py-2 align-top">
                        {item.coverUrl ? (
                          <img src={item.coverUrl} alt={item.title || ''} loading="lazy" referrerPolicy="no-referrer" className="aspect-video w-full rounded object-cover" />
                        ) : item.token ? (
                          <CoverImage token={item.token} cover={item.cover} full alt={item.title || item.token} className="aspect-video w-full rounded" />
                        ) : (
                          <span className="grid aspect-video w-full place-items-center rounded border border-[color:var(--border)] text-[color:var(--subtle)]"><Link2 className="size-3.5" /></span>
                        )}
                      </td>
                      <td className="min-w-0 px-2 py-2 align-top">
                        <div className="truncate text-[11px] font-medium" title={item.title || item.url}>{item.title || item.url || `#${item.id}`}</div>
                        <div className="mt-0.5 flex min-w-0 items-center gap-1 text-[9px] text-[color:var(--subtle)]">
                          <span className="shrink-0">{item.source || '未知来源'}</span>
                          <span className="shrink-0">·</span>
                          <span className="truncate" title={item.url}>{item.url || item.pageUrl || '—'}</span>
                        </div>
                        {item.error || item.probeError ? (
                          <div className="mt-0.5 truncate text-[9px] text-[color:var(--danger)]" title={item.error || item.probeError}>
                            {item.error || item.probeError}
                          </div>
                        ) : null}
                      </td>
                      <td className="px-2 py-2 align-top">
                        <div className="truncate text-[10px] text-[color:var(--muted)]" title={item.chartId}>{item.chartId ? chartName(item.chartId) : '未关联榜单'}</div>
                        {item.chartKey ? <div className="mt-0.5 truncate text-[9px] text-[color:var(--subtle)]">{item.chartKey}</div> : null}
                      </td>
                      <td className="px-2 py-2 align-top">
                        <Badge tone={inboxStatusTone(item.status)}>{INBOX_STATUS_LABEL[item.status]}</Badge>
                        <div className="mt-1 text-[9px] text-[color:var(--subtle)]">{item.hasRow ? '可直接入库' : '需解析'}</div>
                      </td>
                      <td className="px-2 py-2 align-top text-[9px] text-[color:var(--subtle)]">
                        <div>{item.size ? formatBytes(item.size) : '—'}</div>
                        <div className="mt-0.5 truncate">{item.contentType?.split(';')[0] || '—'}</div>
                      </td>
                      <td className="px-2 py-2 align-top text-right" onClick={e => e.stopPropagation()}>
                        <div className="flex items-center justify-end gap-0.5">
                          <Button size="icon-sm" variant="ghost" title="查看详情" onClick={() => setDetailId(item.id)}><Eye className="size-3.5" /></Button>
                          {item.status === 'pending' && item.hasRow ? (
                            <Button size="icon-sm" variant="ghost" title="入库" disabled={busy === 'apply'} onClick={() => void applyItems([item])}><CheckCircle2 className="size-3.5" /></Button>
                          ) : (
                            <Button size="icon-sm" variant="ghost" title="解析" disabled={busy === `resolve-${item.id}` || item.status === 'queued'} onClick={() => void resolveItem(item)}><RefreshCw className={`size-3.5 ${busy === `resolve-${item.id}` ? 'animate-spin' : ''}`} /></Button>
                          )}
                          <Button size="icon-sm" variant="ghost" title={item.status === 'ignored' ? '恢复' : '忽略'} disabled={busy === 'status'} onClick={() => void setStatus([item.id], item.status === 'ignored' ? 'pending' : 'ignored')}><ShieldCheck className="size-3.5" /></Button>
                          <Button size="icon-sm" variant="ghost" title="删除" disabled={busy === 'delete'} onClick={() => void remove([item.id])}><Trash2 className="size-3.5" /></Button>
                        </div>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
          <div className="flex items-center justify-between border-t border-[color:var(--border)] px-3 py-1.5 text-[9px] text-[color:var(--subtle)]">
            <span>拖拽表头边缘调整列宽</span>
            <button
              type="button"
              className="inline-flex items-center gap-1 hover:text-[color:var(--foreground)]"
              onClick={inboxColumns.reset}
            >
              <RotateCcw className="size-3" /> 重置列宽
            </button>
          </div>
        </div>
      )}

      <InboxDetailDialog
        items={filtered}
        item={detailItem}
        busy={busy}
        onClose={() => setDetailId(null)}
        onSelect={setDetailId}
        onApply={async item => { await applyItems([item]) }}
        onResolve={resolveItem}
        onStatus={setStatus}
        onDelete={remove}
      />

      <LinkScrapeDialog open={dialogOpen} onOpenChange={o => { setDialogOpen(o); if (!o) void reload() }} onSaved={() => void reload()} />
    </div>
  )
}
