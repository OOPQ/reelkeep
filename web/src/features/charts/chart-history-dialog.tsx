import * as React from 'react'
import { useQuery } from '@tanstack/react-query'
import { History } from 'lucide-react'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Select } from '@/components/ui/select'
import { Badge } from '@/components/ui/badge'
import type { Snapshot } from './types'

type DiffEntry = {
  token: string
  title?: string
  fromRank?: number
  toRank?: number
  change?: number
  status: 'new' | 'out' | 'up' | 'down' | 'same'
}
type Diff = { entries: DiffEntry[]; from: number; to: number }

const DIFF_LABEL: Record<DiffEntry['status'], string> = {
  new: '新上榜',
  out: '掉榜',
  up: '上升',
  down: '下降',
  same: '不变',
}

async function fetchJSON<T>(url: string): Promise<T> {
  const res = await fetch(url, { cache: 'no-store' })
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return res.json() as Promise<T>
}

export function ChartHistoryDialog({
  open,
  onOpenChange,
  chartId,
  chartName,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  chartId: string
  chartName?: string
}) {
  const [from, setFrom] = React.useState(0)
  const [to, setTo] = React.useState(0)
  const snapshots = useQuery<{ snapshots: Snapshot[] }>({
    queryKey: ['chart-snapshots', chartId],
    queryFn: () => fetchJSON(`/api/charts/${encodeURIComponent(chartId)}/snapshots?limit=50`),
    enabled: open && !!chartId,
  })
  const list = snapshots.data?.snapshots || []

  React.useEffect(() => {
    if (!open || !list.length) return
    setTo(current => list.some(item => item.id === current) ? current : list[0].id)
    setFrom(current => list.some(item => item.id === current) ? current : (list[1]?.id || list[0].id))
  }, [open, list])

  const diff = useQuery<{ diff: Diff }>({
    queryKey: ['chart-diff', chartId, from, to],
    queryFn: () => fetchJSON(`/api/charts/${encodeURIComponent(chartId)}/diff?from=${from}&to=${to}`),
    enabled: open && !!chartId && from > 0 && to > 0 && from !== to,
  })
  const rows = diff.data?.diff.entries || []
  const counts = React.useMemo(() => {
    const out: Record<string, number> = { new: 0, out: 0, up: 0, down: 0, same: 0 }
    for (const row of rows) out[row.status] = (out[row.status] || 0) + 1
    return out
  }, [rows])
  const options = list.map(item => ({
    value: String(item.id),
    label: `${item.capturedAt || '—'} · ${item.total} 条${item.status === 'failed' ? ' · 失败' : ''}`,
  }))

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        title="榜单历史"
        description={chartName ? `${chartName} · 最近 50 次快照，选择两次查看变化` : '选择两次快照查看变化'}
        size="xl"
      >
        <div className="grid gap-3 p-4 md:grid-cols-[320px_minmax(0,1fr)]">
          <div className="min-h-0 rounded-card border border-border">
            <div className="flex items-center gap-2 border-b border-border px-3 py-2 text-caption font-medium">
              <History className="size-3.5 text-primary" /> 最近快照
            </div>
            <div className="max-h-[420px] overflow-auto">
              {snapshots.isLoading ? <div className="px-3 py-8 text-center text-meta text-subtle">读取中…</div> : null}
              {!snapshots.isLoading && !list.length ? <div className="px-3 py-8 text-center text-meta text-subtle">还没有历史快照</div> : null}
              {list.map(item => (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => {
                    setTo(item.id)
                    const index = list.findIndex(s => s.id === item.id)
                    if (from === item.id || from === 0) setFrom(list[index + 1]?.id || item.id)
                  }}
                  className={`flex w-full items-center gap-2 border-b border-border px-3 py-2 text-left last:border-b-0 hover:bg-surface-2 ${item.id === to ? 'bg-primary-soft' : ''}`}
                >
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-caption">{item.capturedAt || '未知时间'}</span>
                    <span className="block text-meta text-subtle">{item.total} 条</span>
                  </span>
                  <Badge tone={item.status === 'ok' ? 'ok' : 'bad'}>{item.status === 'ok' ? '成功' : '失败'}</Badge>
                </button>
              ))}
            </div>
          </div>

          <div className="min-w-0 space-y-3">
            <div className="flex flex-wrap items-end gap-2">
              <div className="space-y-1">
                <div className="ui-field-label">对比起点</div>
                <Select aria-label="对比起点" value={String(from)} onValueChange={value => setFrom(Number(value))} options={options} className="w-[230px]" />
              </div>
              <span className="pb-1 text-meta text-subtle">→</span>
              <div className="space-y-1">
                <div className="ui-field-label">对比终点</div>
                <Select aria-label="对比终点" value={String(to)} onValueChange={value => setTo(Number(value))} options={options} className="w-[230px]" />
              </div>
            </div>

            {from === to ? (
              <div className="rounded-card border border-border px-4 py-10 text-center text-meta text-subtle">选择两个不同快照后查看变化</div>
            ) : diff.isError ? (
              <div className="rounded-card border border-danger-soft-border px-4 py-6 text-meta text-danger">对比失败，请稍后重试</div>
            ) : (
              <>
                <div className="flex flex-wrap gap-1.5">
                  {(['new', 'up', 'down', 'out', 'same'] as const).map(key => (
                    <Badge key={key} tone={key === 'new' ? 'ok' : key === 'out' ? 'bad' : 'muted'}>
                      {DIFF_LABEL[key]} {counts[key] || 0}
                    </Badge>
                  ))}
                </div>
                <div className="max-h-[360px] overflow-auto rounded-card border border-border">
                  {rows.length ? rows.slice(0, 200).map(row => (
                    <div key={`${row.token}-${row.status}`} className="flex items-center gap-2 border-b border-border px-3 py-2 text-meta last:border-b-0">
                      <Badge tone={row.status === 'new' ? 'ok' : row.status === 'out' ? 'bad' : 'muted'}>{DIFF_LABEL[row.status]}</Badge>
                      <span className="min-w-0 flex-1 truncate">{row.title || row.token}</span>
                      <span className="shrink-0 tabular-nums text-subtle">
                        {row.fromRank ? `#${row.fromRank}` : '—'} → {row.toRank ? `#${row.toRank}` : '—'}
                      </span>
                    </div>
                  )) : <div className="px-3 py-8 text-center text-meta text-subtle">这两次快照没有条目变化</div>}
                </div>
              </>
            )}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}
