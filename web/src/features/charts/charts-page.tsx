import * as React from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { BarChart3, RefreshCw } from 'lucide-react'
import { toast } from 'sonner'
import { post } from '@/lib/api'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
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
  score?: number
}

type ChartInfo = { chart: Chart; latest?: Snapshot }

async function fetchJSON<T>(path: string): Promise<T> {
  const res = await fetch(path, { cache: 'no-store' })
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return res.json() as Promise<T>
}

export function ChartsPage() {
  const qc = useQueryClient()
  const chartsQuery = useQuery<{ ok: boolean; charts: ChartInfo[] }>({
    queryKey: ['charts'],
    queryFn: () => fetchJSON('/api/charts'),
    refetchInterval: 30000,
  })
  const charts = chartsQuery.data?.charts || []
  const [selected, setSelected] = React.useState('')
  const [busy, setBusy] = React.useState('')
  const [importing, setImporting] = React.useState(false)
  const activeId = selected || charts[0]?.chart.id || ''
  const latestQuery = useQuery<{ ok: boolean; snapshot: Snapshot | null }>({
    queryKey: ['chart-latest', activeId],
    queryFn: () => fetchJSON(`/api/charts/${encodeURIComponent(activeId)}/latest`),
    enabled: !!activeId,
  })
  const snapshot = latestQuery.data?.snapshot
  const chart = charts.find(c => c.chart.id === activeId)?.chart

  const runFetch = async (id: string) => {
    setBusy(id)
    try {
      const r = await post<{ ok: boolean; unchanged?: boolean; error?: string; snapshot?: Snapshot }>(
        `/api/charts/${encodeURIComponent(id)}/fetch`,
        { limit: 50 },
      )
      if (!r.ok) throw new Error(r.error || '抓取失败')
      toast.success(r.unchanged ? '榜单没有变化' : `已抓取 ${r.snapshot?.total || 0} 条`)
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

  return (
    <div className="grid gap-4 lg:grid-cols-[280px_1fr]">
      <Card className="overflow-hidden">
        <div className="border-b border-[color:var(--border)] px-4 py-3">
          <div className="text-[10px] tracking-[.9px] text-[color:var(--subtle)]">CHARTS</div>
          <div className="mt-0.5 text-[13px] font-semibold">热门榜单</div>
        </div>
        <div className="max-h-[70vh] overflow-auto p-2">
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
                <button
                  key={info.chart.id}
                  type="button"
                  onClick={() => setSelected(info.chart.id)}
                  className={cn(
                    'mb-1 flex w-full items-center justify-between gap-2 rounded-md px-2.5 py-2 text-left transition-colors',
                    active
                      ? 'bg-[color:var(--surface-2)] text-[color:var(--text)]'
                      : 'text-[color:var(--muted)] hover:bg-[color:var(--surface-2)]',
                  )}
                >
                  <span className="min-w-0">
                    <span className="block truncate text-[12px] font-medium">{info.chart.name}</span>
                    <span className="block truncate text-[9px] text-[color:var(--subtle)]">
                      {info.chart.provider} · {info.chart.kind}
                      {info.latest ? ` · ${info.latest.total} 条` : ''}
                    </span>
                  </span>
                  <Badge tone={info.latest?.status === 'ok' ? 'ok' : info.latest ? 'bad' : 'muted'}>
                    {info.latest?.status || '未抓取'}
                  </Badge>
                </button>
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
            </div>
          </div>
          <div className="flex items-center gap-2">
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
              disabled={!activeId || !!busy}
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
          <div className="max-h-[70vh] overflow-auto">
            <table className="w-full text-left text-[11px]">
              <thead className="sticky top-0 bg-[color:var(--surface)] text-[9px] uppercase tracking-[.8px] text-[color:var(--subtle)]">
                <tr>
                  <th className="w-12 px-4 py-2">#</th>
                  <th className="px-2 py-2">标题</th>
                  <th className="px-2 py-2">token</th>
                  <th className="w-24 px-4 py-2 text-right">热度</th>
                </tr>
              </thead>
              <tbody>
                {(snapshot.entries || []).map(e => (
                  <tr key={`${e.rank}-${e.token}`} className="border-t border-[color:var(--border)]">
                    <td className="px-4 py-2 tabular-nums text-[color:var(--subtle)]">{e.rank}</td>
                    <td className="max-w-0 truncate px-2 py-2">
                      {e.pageUrl ? (
                        <a className="hover:underline" href={e.pageUrl} target="_blank" rel="noreferrer">
                          {e.title || e.token}
                        </a>
                      ) : (
                        e.title || e.token
                      )}
                    </td>
                    <td className="max-w-[220px] truncate px-2 py-2 font-mono text-[10px] text-[color:var(--muted)]">
                      {e.token}
                    </td>
                    <td className="px-4 py-2 text-right tabular-nums text-[color:var(--muted)]">
                      {e.score ? Math.round(e.score).toLocaleString() : '—'}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  )
}
