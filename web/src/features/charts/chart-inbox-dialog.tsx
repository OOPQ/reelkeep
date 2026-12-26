import * as React from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import { CheckCircle2, ExternalLink, RefreshCw, ShieldCheck, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import type { LinkCandidate } from '@/types'
import type { Chart } from './types'
import { post } from '@/lib/api'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { ApiError } from '@/components/api-error'

const STATUS_LABEL: Record<LinkCandidate['status'], string> = {
  pending: '待确认',
  queued: '解析中',
  added: '已入库',
  ignored: '已忽略',
  failed: '失败',
}

const STATUS_TONE: Record<LinkCandidate['status'], 'ok' | 'bad' | 'muted' | 'new'> = {
  pending: 'new',
  queued: 'muted',
  added: 'ok',
  ignored: 'muted',
  failed: 'bad',
}

async function fetchJSON<T>(path: string): Promise<T> {
  const res = await fetch(path, { cache: 'no-store' })
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return res.json() as Promise<T>
}

export function ChartInboxDialog({
  open,
  onOpenChange,
  chart,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  chart?: Chart
}) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [busy, setBusy] = React.useState('')
  const chartId = chart?.id || ''
  const query = useQuery<{ ok: boolean; items: LinkCandidate[]; total: number }>({
    queryKey: ['chart-inbox', chartId],
    queryFn: () => fetchJSON(`/api/inbox?chartId=${encodeURIComponent(chartId)}&limit=200`),
    enabled: open && !!chartId,
    refetchInterval: q => (q.state.data?.items || []).some(i => i.status === 'queued') ? 2500 : false,
  })
  const items = (query.data?.items || []).filter(i => i.status !== 'added' && i.status !== 'ignored')
  const pending = items.filter(i => i.status === 'pending' && i.hasRow)

  const invalidate = async () => {
    await Promise.all([
      qc.invalidateQueries({ queryKey: ['chart-inbox', chartId] }),
      qc.invalidateQueries({ queryKey: ['chart-latest', chartId] }),
      qc.invalidateQueries({ queryKey: ['chart-latest-all', chartId] }),
      qc.invalidateQueries({ queryKey: ['inbox'] }),
      qc.invalidateQueries({ queryKey: ['inbox-counts'] }),
      qc.invalidateQueries({ queryKey: ['charts'] }),
      qc.invalidateQueries({ queryKey: ['state'] }),
    ])
  }

  const apply = async (ids: number[], download = true) => {
    if (!ids.length) {
      toast.info('没有可直接入库的条目，请先解析')
      return
    }
    setBusy('apply')
    try {
      const r = await post<{ ok: boolean; applied?: number; skipped?: number; failed?: number; needsResolve?: number[]; queued?: number; downloadFailed?: number; error?: string }>(
        '/api/inbox/apply',
        { ids, download },
      )
      if (!r.ok) throw new Error(r.error || '入库失败')
      if (r.needsResolve?.length) toast.info(`${r.needsResolve.length} 条需要先解析，未入库`)
      toast.success(`已入库 ${r.applied || 0} 条${download ? `，入队 ${r.queued || 0} 条` : ''}，跳过 ${r.skipped || 0} 条`)
      if (download && r.downloadFailed) toast.error(`${r.downloadFailed} 条未能加入下载队列，可从媒体库重试`)
      await invalidate()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const setStatus = async (ids: number[], status: LinkCandidate['status']) => {
    if (!ids.length) return
    setBusy('status')
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/inbox/status', { ids, status })
      if (!r.ok) throw new Error(r.error || '更新失败')
      await invalidate()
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
      await invalidate()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const resolve = async (item: LinkCandidate) => {
    const url = item.url || item.pageUrl
    if (!url) {
      toast.error('没有可解析的地址')
      return
    }
    setBusy(`resolve-${item.id}`)
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/scrape', { urls: [url] })
      if (!r.ok) throw new Error(r.error || '提交失败')
      toast.success('已开始解析，结果会回到采集箱')
      await invalidate()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        title={`采集箱预览${chart ? ` · ${chart.name}` : ''}`}
        description="这里显示当前榜单尚未入库的抓取结果；可以直接解析、入库、忽略或删除。"
        size="lg"
      >
        <div className="space-y-3 p-4">
          <div className="flex flex-wrap items-center gap-2">
            <div className="mr-auto flex items-center gap-2 text-caption">
              <Badge tone="new">待确认 {items.filter(i => i.status === 'pending').length}</Badge>
              <Badge tone="muted">解析中 {items.filter(i => i.status === 'queued').length}</Badge>
              {items.some(i => i.status === 'failed') ? <Badge tone="bad">失败 {items.filter(i => i.status === 'failed').length}</Badge> : null}
            </div>
            <Button
              size="sm"
              disabled={!pending.length || busy === 'apply'}
              onClick={() => void apply(pending.map(i => i.id), true)}
            >
              <CheckCircle2 className="mr-1.5 size-3.5" /> 入库并下载
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={!pending.length || busy === 'apply'}
              onClick={() => void apply(pending.map(i => i.id), false)}
            >
              仅入库
            </Button>
            <Button size="sm" variant="outline" onClick={() => void query.refetch()} disabled={query.isFetching}>
              <RefreshCw className={query.isFetching ? 'size-3.5 animate-spin' : 'size-3.5'} /> 刷新
            </Button>
            <Button
              size="sm"
              variant="ghost"
              onClick={() => {
                onOpenChange(false)
                navigate(`/inbox?chart=${encodeURIComponent(chartId)}`)
              }}
            >
              查看全部
            </Button>
          </div>

          {query.isLoading ? (
            <div className="space-y-2">
              <Skeleton className="h-16" />
              <Skeleton className="h-16" />
            </div>
          ) : query.error ? (
            <ApiError error={query.error} />
          ) : items.length === 0 ? (
            <div className="rounded-lg border border-dashed border-border px-4 py-12 text-center text-caption text-subtle">
              当前榜单没有未入库的数据。
            </div>
          ) : (
            <div className="max-h-[58vh] space-y-2 overflow-auto pr-0.5">
              {items.map(item => (
                <div key={item.id} className="rounded-lg border border-border bg-surface-2 p-2.5">
                  <div className="flex gap-2.5">
                    {item.coverUrl ? (
                      <img
                        src={item.coverUrl}
                        alt={item.title || ''}
                        loading="lazy"
                        referrerPolicy="no-referrer"
                        className="h-20 w-32 shrink-0 rounded-md bg-surface-3 object-contain"
                      />
                    ) : (
                      <div className="grid h-20 w-32 shrink-0 place-items-center rounded-md bg-surface-3 text-meta text-subtle">
                        无封面
                      </div>
                    )}
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="truncate text-caption font-medium">{item.title || item.url || item.pageUrl || `#${item.id}`}</span>
                        <Badge tone={STATUS_TONE[item.status]}>{STATUS_LABEL[item.status]}</Badge>
                      </div>
                      <div className="mt-1 flex flex-wrap gap-x-2 gap-y-0.5 text-meta text-subtle">
                        <span>{item.source || '未知来源'}</span>
                        {item.chartKey ? <span>{item.chartKey}</span> : null}
                        {item.token ? <span className="max-w-[360px] truncate font-mono">{item.token}</span> : null}
                        {item.error ? <span className="text-danger">{item.error}</span> : null}
                        {item.probeError ? <span className="text-danger">{item.probeError}</span> : null}
                      </div>
                      <div className="mt-1.5 flex flex-wrap items-center gap-2">
                        {item.status === 'pending' ? (
                          item.hasRow ? (
                            <>
                              <Button size="sm" className="h-6 px-2 text-meta" onClick={() => void apply([item.id], true)} disabled={!!busy}>
                                <CheckCircle2 className="size-3" /> 入库并下载
                              </Button>
                              <Button size="sm" variant="outline" className="h-6 px-2 text-meta" onClick={() => void apply([item.id], false)} disabled={!!busy}>
                                仅入库
                              </Button>
                            </>
                          ) : (
                            <Button size="sm" className="h-6 px-2 text-meta" onClick={() => void resolve(item)} disabled={!!busy}>
                              <RefreshCw className={busy === `resolve-${item.id}` ? 'size-3 animate-spin' : 'size-3'} /> 解析
                            </Button>
                          )
                        ) : null}
                        <button
                          type="button"
                          className="inline-flex items-center gap-1 text-meta text-subtle hover:underline"
                          onClick={() => void setStatus([item.id], item.status === 'ignored' ? 'pending' : 'ignored')}
                          disabled={!!busy}
                        >
                          <ShieldCheck className="size-3" /> {item.status === 'ignored' ? '恢复' : '忽略'}
                        </button>
                        <button
                          type="button"
                          className="inline-flex items-center gap-1 text-meta text-danger hover:underline"
                          onClick={() => void remove([item.id])}
                          disabled={!!busy}
                        >
                          <Trash2 className="size-3" /> 删除
                        </button>
                        {item.pageUrl ? (
                          <a
                            href={item.pageUrl}
                            target="_blank"
                            rel="noreferrer"
                            className="inline-flex items-center gap-1 text-meta text-subtle hover:text-foreground"
                          >
                            <ExternalLink className="size-3" /> 原页面
                          </a>
                        ) : null}
                      </div>
                    </div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}
