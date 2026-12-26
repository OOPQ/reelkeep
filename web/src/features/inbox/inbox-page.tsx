import * as React from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate, useSearchParams } from 'react-router-dom'
import {
  CheckCircle2,
  Download,
  Eye,
  Inbox,
  Link2,
  MoreHorizontal,
  RefreshCw,
  RotateCcw,
  ShieldCheck,
  Trash2,
} from 'lucide-react'
import type { LinkCandidate } from '@/types'
import type { ChartInfo } from '@/features/charts/types'
import { post } from '@/lib/api'
import { formatBytes } from '@/lib/utils'
import { useStableBusy } from '@/lib/use-stable-busy'
import { ColumnResizeHandle, useResizableColumns } from '@/lib/resizable-columns'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Badge } from '@/components/ui/badge'
import { CoverImage } from '@/components/cover-image'
import { Select } from '@/components/ui/select'
import { IconButton } from '@/components/ui/icon-button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Page, PageBody, PageHeader, PageToolbar } from '@/components/layout/page'
import { SearchField, SegmentedControl } from '@/components/layout/toolbar'
import { EmptyState, ErrorState, LoadingState } from '@/components/layout/state'
import { INBOX_STATUS_LABEL, inboxStatusTone } from './inbox-status'
import { InboxDetailDialog } from './inbox-detail-dialog'

type StatusFilter = 'pending' | 'queued' | 'failed' | 'added' | 'ignored'

const INBOX_COLUMNS_KEY = 'pektino.inbox.columns.v1'
const INBOX_COLUMN_DEFAULTS = { select: 40, cover: 112, chart: 160, status: 100, info: 120, actions: 148 }
const INBOX_COLUMN_MINS = { select: 36, cover: 72, chart: 100, status: 78, info: 84, actions: 120 }
const INBOX_COLUMN_MAXS = { select: 64, cover: 400, chart: 320, status: 200, info: 240, actions: 240 }

const STATUS_TABS: Array<{ key: StatusFilter; label: string }> = [
  { key: 'pending', label: '待确认' },
  { key: 'queued', label: '解析中' },
  { key: 'failed', label: '失败' },
  { key: 'added', label: '已入库' },
  { key: 'ignored', label: '已忽略' },
]

function matchesStatus(item: LinkCandidate, filter: StatusFilter) {
  return item.status === filter
}

export function InboxPage() {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()
  const chartFilter = searchParams.get('chart') || ''
  const [statusFilter, setStatusFilter] = React.useState<StatusFilter>('pending')
  const [queryText, setQueryText] = React.useState('')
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
      const response = await fetch(`/api/inbox?limit=500${suffix}`, { cache: 'no-store' })
      if (!response.ok) throw new Error('读取采集箱失败')
      return response.json()
    },
    refetchInterval: result => (result.state.data?.items || []).some(item => item.status === 'queued') ? 2500 : false,
  })
  const showSyncing = useStableBusy(query.isFetching)
  const chartsQuery = useQuery<{ ok: boolean; charts: ChartInfo[] }>({
    queryKey: ['charts'],
    queryFn: async () => {
      const response = await fetch('/api/charts', { cache: 'no-store' })
      if (!response.ok) throw new Error('读取榜单失败')
      return response.json()
    },
  })
  const chartCounts = useQuery<{ ok: boolean; counts: Record<string, number> }>({
    queryKey: ['inbox-counts'],
    queryFn: async () => {
      const response = await fetch('/api/inbox/chart-counts', { cache: 'no-store' })
      if (!response.ok) throw new Error('读取榜单计数失败')
      return response.json()
    },
  })
  const charts = chartsQuery.data?.charts || []
  const chartName = (id?: string) => charts.find(info => info.chart.id === id)?.chart.name || id || '未关联榜单'
  const allItems = query.data?.items || []
  const needle = queryText.trim().toLowerCase()
  const filtered = allItems.filter(item => matchesStatus(item, statusFilter) && (
    !needle ||
    (item.title || '').toLowerCase().includes(needle) ||
    (item.url || '').toLowerCase().includes(needle) ||
    (item.pageUrl || '').toLowerCase().includes(needle) ||
    (item.source || '').toLowerCase().includes(needle) ||
    (item.chartKey || '').toLowerCase().includes(needle)
  ))
  const detailItem = detailId === null ? null : filtered.find(item => item.id === detailId) || null

  React.useEffect(() => {
    setSelected(previous => {
      const allowed = new Set(filtered.map(item => item.id))
      const next = new Set([...previous].filter(id => allowed.has(id)))
      return next.size === previous.size ? previous : next
    })
  }, [filtered])

  const setChart = (id: string) => {
    setSearchParams(previous => {
      const next = new URLSearchParams(previous)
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
    qc.invalidateQueries({ queryKey: ['chart-latest'] }),
    qc.invalidateQueries({ queryKey: ['chart-latest-all'] }),
    qc.invalidateQueries({ queryKey: ['inbox-counts'] }),
    qc.invalidateQueries({ queryKey: ['charts'] }),
    qc.invalidateQueries({ queryKey: ['state'] }),
  ])

  const toggle = (id: number, checked: boolean) => {
    setSelected(previous => {
      const next = new Set(previous)
      if (checked) next.add(id)
      else next.delete(id)
      return next
    })
  }

  const setStatus = async (ids: number[], status: LinkCandidate['status']) => {
    if (!ids.length) return
    setBusy('status')
    try {
      const result = await post<{ ok: boolean; error?: string }>('/api/inbox/status', { ids, status })
      if (!result.ok) throw new Error(result.error || '更新失败')
      setSelected(new Set())
      await reload()
    } catch (statusError) {
      toast.error((statusError as Error).message)
    } finally {
      setBusy('')
    }
  }

  const applyItems = async (candidateItems: LinkCandidate[], download = true) => {
    const ids = candidateItems.filter(item => item.status === 'pending').map(item => item.id)
    if (!ids.length) {
      toast.info('没有可入库的待确认项，请先解析')
      return
    }
    setBusy('apply')
    try {
      const result = await post<{
        ok: boolean
        applied?: number
        skipped?: number
        failed?: number
        needsResolve?: number[]
        queued?: number
        downloadFailed?: number
        error?: string
      }>('/api/inbox/apply', { ids, download })
      if (!result.ok) throw new Error(result.error || '入库失败')
      if (result.needsResolve?.length) toast.info(`${result.needsResolve.length} 条需要先解析，未入库`)
      toast.success(
        `已入库 ${result.applied || 0} 条${download ? `，入队 ${result.queued || 0} 条` : ''}，跳过 ${result.skipped || 0} 条`,
      )
      if (download && result.downloadFailed) toast.error(`${result.downloadFailed} 条未能加入下载队列，可从媒体库重试`)
      setSelected(new Set())
      await reload()
    } catch (applyError) {
      toast.error((applyError as Error).message)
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
      const result = await post<{ ok: boolean; error?: string }>('/api/scrape', { urls: [url] })
      if (!result.ok) throw new Error(result.error || '提交失败')
      toast.success('已开始解析，完成后回到采集箱确认')
      await reload()
    } catch (resolveError) {
      toast.error((resolveError as Error).message)
    } finally {
      setBusy('')
    }
  }

  const retryDownload = async (item: LinkCandidate) => {
    if (!item.token) {
      toast.error('这个采集项没有可下载的 token')
      return
    }
    setBusy('apply')
    try {
      const result = await post<{ ok: boolean; error?: string }>('/api/download', {
        tokens: [item.token],
        engine: 'native',
      })
      if (!result.ok) throw new Error(result.error || '下载失败')
      toast.success('已重新加入下载队列')
      await reload()
    } catch (retryError) {
      toast.error((retryError as Error).message)
    } finally {
      setBusy('')
    }
  }

  const remove = async (ids: number[]) => {
    if (!ids.length) return
    setBusy('delete')
    try {
      const result = await fetch('/api/inbox/items', {
        method: 'DELETE',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ids }),
      }).then(response => response.json()) as { ok: boolean; error?: string }
      if (!result.ok) throw new Error(result.error || '删除失败')
      setSelected(new Set())
      await reload()
    } catch (deleteError) {
      toast.error((deleteError as Error).message)
    } finally {
      setBusy('')
    }
  }

  const selectedItems = filtered.filter(item => selected.has(item.id))
  const allSelected = filtered.length > 0 && selected.size === filtered.length
  const someSelected = selected.size > 0 && !allSelected
  const countFor = (key: StatusFilter) => allItems.filter(item => matchesStatus(item, key)).length

  return (
    <Page>
      <PageHeader
        title="采集箱"
        meta={showSyncing ? <span className="text-primary" title="后台自动刷新，不影响当前操作">同步中…</span> : undefined}
        actions={
          <IconButton label="刷新" size="sm" onClick={() => void reload()} disabled={query.isFetching}>
            <RefreshCw className={query.isFetching ? 'size-4 animate-spin' : 'size-4'} />
          </IconButton>
        }
      />

      <PageToolbar>
        <div className="flex flex-wrap items-center gap-2">
          <SegmentedControl
            value={statusFilter}
            items={STATUS_TABS.map(tab => ({
              value: tab.key,
              label: tab.label,
              count: tab.key === 'added' ? undefined : countFor(tab.key),
            }))}
            onChange={value => setStatusFilter(value)}
            ariaLabel="采集箱状态"
          />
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
            className="w-[220px]"
          />
          <SearchField
            value={queryText}
            onValueChange={setQueryText}
            placeholder="搜索标题、来源、链接"
            ariaLabel="搜索采集箱"
          />
          <IconButton label="重置列宽" size="sm" onClick={inboxColumns.reset}>
            <RotateCcw className="size-3.5" />
          </IconButton>
        </div>
      </PageToolbar>

      <PageBody>
        {query.isLoading ? (
          <LoadingState label="读取采集箱…" />
        ) : query.isError ? (
          <ErrorState title="读取采集箱失败" error={query.error} onRetry={() => void reload()} busy={query.isFetching} />
        ) : !filtered.length ? (
          <EmptyState
            icon={Inbox}
            title="没有符合条件的采集项"
            description="换一个榜单或状态筛选试试，或者去「获取」页粘贴链接。"
            action={<Button size="sm" variant="outline" onClick={() => navigate('/acquire?mode=link')}>去获取数据</Button>}
          />
        ) : (
          <>
            {selectedItems.length ? (
              <div className="mb-2 flex flex-wrap items-center gap-1.5 rounded-control border border-primary-soft-border bg-primary-soft px-3 py-2 text-caption">
                <span className="text-primary">已选 {selectedItems.length} 条</span>
                <Button size="sm" disabled={busy === 'apply'} onClick={() => void applyItems(selectedItems, true)}>
                  入库并下载
                </Button>
                <Button size="sm" variant="outline" disabled={busy === 'apply'} onClick={() => void applyItems(selectedItems, false)}>
                  仅入库
                </Button>
                <Button size="sm" variant="ghost" disabled={busy === 'status'} onClick={() => void setStatus(selectedItems.map(item => item.id), 'pending')}>
                  恢复待确认
                </Button>
                <Button size="sm" variant="ghost" disabled={busy === 'status'} onClick={() => void setStatus(selectedItems.map(item => item.id), 'ignored')}>
                  <ShieldCheck className="size-3" /> 忽略
                </Button>
                <Button size="sm" variant="ghost" disabled={busy === 'delete'} className="text-danger" onClick={() => void remove(selectedItems.map(item => item.id))}>
                  <Trash2 className="size-3" /> 删除
                </Button>
                <Button size="sm" variant="ghost" className="ml-auto" onClick={() => setSelected(new Set())}>
                  清空
                </Button>
              </div>
            ) : null}

            <div className="overflow-hidden rounded-card border border-border bg-surface">
              <div className="ui-scroll max-h-[calc(100vh-300px)] overflow-auto">
                <table
                  className="w-full table-fixed border-collapse text-left text-caption"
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
                  <thead className="sticky top-0 z-10 border-b border-border bg-surface-2 text-meta uppercase tracking-[.6px] text-subtle">
                    <tr>
                      <th className="px-2 py-2 text-center">
                        <Checkbox
                          checked={allSelected ? true : someSelected ? 'indeterminate' : false}
                          onCheckedChange={checked => setSelected(checked === true ? new Set(filtered.map(item => item.id)) : new Set())}
                          aria-label="选择全部采集箱项"
                        />
                      </th>
                      <th className="relative px-2 py-2">
                        封面
                        <ColumnResizeHandle label="封面" active={inboxColumns.resizing === 'cover'} onResize={event => inboxColumns.startResize('cover', event)} onReset={() => inboxColumns.resetColumn('cover')} />
                      </th>
                      <th className="px-2 py-2">标题 / 来源</th>
                      <th className="relative px-2 py-2">
                        榜单
                        <ColumnResizeHandle label="榜单" active={inboxColumns.resizing === 'chart'} onResize={event => inboxColumns.startResize('chart', event)} onReset={() => inboxColumns.resetColumn('chart')} />
                      </th>
                      <th className="relative px-2 py-2">
                        状态
                        <ColumnResizeHandle label="状态" active={inboxColumns.resizing === 'status'} onResize={event => inboxColumns.startResize('status', event)} onReset={() => inboxColumns.resetColumn('status')} />
                      </th>
                      <th className="relative px-2 py-2">
                        信息
                        <ColumnResizeHandle label="信息" active={inboxColumns.resizing === 'info'} onResize={event => inboxColumns.startResize('info', event)} onReset={() => inboxColumns.resetColumn('info')} />
                      </th>
                      <th className="relative px-2 py-2 text-right">
                        操作
                        <ColumnResizeHandle label="操作" active={inboxColumns.resizing === 'actions'} onResize={event => inboxColumns.startResize('actions', event)} onReset={() => inboxColumns.resetColumn('actions')} />
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {filtered.map(item => {
                      const checked = selected.has(item.id)
                      const pendingReady = item.status === 'pending' && item.hasRow
                      return (
                        <tr
                          key={item.id}
                          className={`cursor-pointer border-b border-border last:border-0 hover:bg-surface-2 ${checked ? 'bg-primary-soft' : ''}`}
                          onClick={() => setDetailId(item.id)}
                        >
                          <td className="px-2 py-2 align-top" onClick={event => event.stopPropagation()}>
                            <Checkbox checked={checked} onCheckedChange={value => toggle(item.id, value === true)} aria-label={`选择 ${item.title || item.url}`} />
                          </td>
                          <td className="px-2 py-2 align-top">
                            {item.coverUrl ? (
                              <img src={item.coverUrl} alt={item.title || ''} loading="lazy" referrerPolicy="no-referrer" className="aspect-video w-full rounded bg-surface-2 object-contain" />
                            ) : item.token ? (
                              <CoverImage token={item.token} cover={item.cover} full alt={item.title || item.token} fit="contain" backdrop className="aspect-video w-full rounded" />
                            ) : (
                              <span className="grid aspect-video w-full place-items-center rounded border border-border text-subtle"><Link2 className="size-3.5" /></span>
                            )}
                          </td>
                          <td className="min-w-0 px-2 py-2 align-top">
                            <div className="truncate text-caption font-medium" title={item.title || item.url}>{item.title || item.url || `#${item.id}`}</div>
                            <div className="mt-0.5 flex min-w-0 items-center gap-1 text-meta text-subtle">
                              <span className="shrink-0">{item.source || '未知来源'}</span>
                              <span className="shrink-0">·</span>
                              <span className="truncate" title={item.url}>{item.url || item.pageUrl || '—'}</span>
                            </div>
                            {item.error || item.probeError ? (
                              <div className="mt-0.5 truncate text-meta text-danger" title={item.error || item.probeError}>
                                {item.error || item.probeError}
                              </div>
                            ) : null}
                          </td>
                          <td className="px-2 py-2 align-top">
                            <div className="truncate text-meta text-muted" title={item.chartId}>{item.chartId ? chartName(item.chartId) : '未关联榜单'}</div>
                            {item.chartKey ? <div className="mt-0.5 truncate text-meta text-subtle">{item.chartKey}</div> : null}
                          </td>
                          <td className="px-2 py-2 align-top">
                            <Badge tone={inboxStatusTone(item.status)}>{INBOX_STATUS_LABEL[item.status]}</Badge>
                            <div className="mt-1 text-meta text-subtle">
                              {item.status === 'added'
                                ? item.fileState === 'present'
                                  ? '已下载'
                                  : item.downloadState === 'failed'
                                    ? '下载失败'
                                    : item.downloadState === 'queued' || item.downloadState === 'downloading'
                                      ? '下载中'
                                      : '无文件'
                                : item.hasRow
                                  ? '可直接入库'
                                  : '需解析'}
                            </div>
                          </td>
                          <td className="px-2 py-2 align-top text-meta text-subtle">
                            <div>{item.size ? formatBytes(item.size) : '—'}</div>
                            <div className="mt-0.5 truncate">{item.contentType?.split(';')[0] || '—'}</div>
                          </td>
                          <td className="px-2 py-2 align-top text-right" onClick={event => event.stopPropagation()}>
                            <div className="flex items-center justify-end gap-1">
                              {pendingReady ? (
                                <Button size="sm" disabled={busy === 'apply'} onClick={() => void applyItems([item], true)}>
                                  <Download className="size-3.5" /> 入库
                                </Button>
                              ) : item.status === 'added' && item.fileState !== 'present' ? (
                                <Button size="sm" variant="outline" disabled={busy === 'apply'} onClick={() => void retryDownload(item)}>
                                  <Download className="size-3.5" /> 重试
                                </Button>
                              ) : (
                                <Button size="sm" variant="outline" disabled={busy === `resolve-${item.id}` || item.status === 'queued'} onClick={() => void resolveItem(item)}>
                                  <RefreshCw className="size-3.5" /> 解析
                                </Button>
                              )}
                              <DropdownMenu>
                                <DropdownMenuTrigger asChild>
                                  <IconButton label="更多操作" size="sm"><MoreHorizontal className="size-3.5" /></IconButton>
                                </DropdownMenuTrigger>
                                <DropdownMenuContent align="end">
                                  <DropdownMenuItem onSelect={() => setDetailId(item.id)}>
                                    <Eye className="size-3.5" /> 详情
                                  </DropdownMenuItem>
                                  {pendingReady ? (
                                    <DropdownMenuItem onSelect={() => void applyItems([item], false)}>
                                      <CheckCircle2 className="size-3.5" /> 仅入库
                                    </DropdownMenuItem>
                                  ) : null}
                                  <DropdownMenuItem disabled={busy === `resolve-${item.id}` || item.status === 'queued'} onSelect={() => void resolveItem(item)}>
                                    <RefreshCw className="size-3.5" /> 解析
                                  </DropdownMenuItem>
                                  <DropdownMenuSeparator />
                                  <DropdownMenuItem onSelect={() => void setStatus([item.id], item.status === 'ignored' ? 'pending' : 'ignored')}>
                                    <ShieldCheck className="size-3.5" /> {item.status === 'ignored' ? '恢复' : '忽略'}
                                  </DropdownMenuItem>
                                  <DropdownMenuItem onSelect={() => void remove([item.id])} className="text-danger">
                                    <Trash2 className="size-3.5" /> 删除
                                  </DropdownMenuItem>
                                </DropdownMenuContent>
                              </DropdownMenu>
                            </div>
                          </td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            </div>
          </>
        )}
      </PageBody>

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
    </Page>
  )
}
