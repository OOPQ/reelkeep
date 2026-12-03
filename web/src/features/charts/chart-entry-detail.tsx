import * as React from 'react'
import { ChevronLeft, ChevronRight, Download, ExternalLink, Inbox, ShieldCheck, X } from 'lucide-react'
import type { ChartEntry } from './types'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent } from '@/components/ui/dialog'

export function ChartEntryDetailDialog({
  entries,
  total,
  index,
  chartName,
  inboxStatus,
  busy,
  onClose,
  onIndexChange,
  onAddInbox,
  onIngest,
  onIgnore,
}: {
  entries: ChartEntry[]
  total: number
  index: number
  chartName?: string
  inboxStatus: Record<string, string>
  busy?: boolean
  onClose: () => void
  onIndexChange: (index: number) => void
  onAddInbox: (entry: ChartEntry) => Promise<void>
  onIngest: (entry: ChartEntry) => Promise<void>
  onIgnore: (entry: ChartEntry) => Promise<void>
}) {
  const entry = index >= 0 && index < entries.length ? entries[index] : null
  const prev = index > 0 ? entries[index - 1] : null
  const next = index >= 0 && index < entries.length - 1 ? entries[index + 1] : null
  const status = entry ? inboxStatus[entry.token] : undefined
  const statusLabel = status === 'downloaded'
    ? '已下载'
    : status === 'added'
      ? '已入库'
      : status === 'downloading'
        ? '下载中'
        : status === 'download_failed'
          ? '下载失败'
          : status === 'pending' || status === 'queued'
            ? '已在采集箱'
            : status === 'failed'
              ? '上次失败'
              : status === 'ignored'
                ? '已忽略'
                : status === 'recycled'
                  ? '回收站'
                  : status === 'deleted'
                    ? '已删除'
                    : '未入库'
  const blocked = ['downloaded', 'downloading', 'pending', 'queued', 'recycled', 'deleted', 'ignored'].includes(status || '')

  React.useEffect(() => {
    if (!entry) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'ArrowLeft' && prev) onIndexChange(index - 1)
      if (e.key === 'ArrowRight' && next) onIndexChange(index + 1)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [entry, prev, next, index, onIndexChange])

  return (
    <Dialog open={!!entry} onOpenChange={open => { if (!open) onClose() }}>
      <DialogContent
        title="榜单条目预览"
        description={chartName ? `${chartName}${entry ? ` · 第 ${entry.rank} 名` : ''}` : '榜单条目详情'}
        size="lg"
      >
        {entry ? (
          <div className="space-y-3 p-4">
            <div className="flex flex-wrap items-center gap-2">
              <Button
                size="sm"
                variant="outline"
                disabled={!prev}
                onClick={() => prev && onIndexChange(index - 1)}
              >
                <ChevronLeft className="size-3.5" /> 上一项
              </Button>
              <span className="text-meta tabular-nums text-subtle">
                {index + 1} / {Math.max(total, entries.length)}
              </span>
              <Button
                size="sm"
                variant="outline"
                disabled={!next}
                onClick={() => next && onIndexChange(index + 1)}
              >
                下一项 <ChevronRight className="size-3.5" />
              </Button>
              <span className="ml-auto text-meta text-subtle">← / → 切换</span>
            </div>

            <div className="grid gap-4 sm:grid-cols-[360px_1fr]">
              <div className="overflow-hidden rounded-xl border border-border bg-surface-2">
                {entry.coverUrl ? (
                  <img
                    src={entry.coverUrl}
                    alt={entry.title || ''}
                    loading="lazy"
                    referrerPolicy="no-referrer"
                    className="aspect-video w-full bg-surface-2 object-contain"
                  />
                ) : (
                  <div className="grid aspect-video place-items-center text-meta text-subtle">
                    暂无封面
                  </div>
                )}
                <div className="flex items-center justify-between border-t border-border px-3 py-2 text-meta text-subtle">
                  <span>排名 #{entry.rank}</span>
                  <span>{entry.score ? Math.round(entry.score).toLocaleString() : '—'}</span>
                </div>
              </div>

              <div className="min-w-0">
                <div className="text-title font-semibold leading-snug">{entry.title || entry.token}</div>
                <div className="mt-2 flex flex-wrap gap-1.5">
                  <Badge tone={
                    status === 'downloaded' || status === 'added'
                      ? 'ok'
                      : status === 'deleted' || status === 'failed' || status === 'download_failed'
                        ? 'bad'
                        : status === 'recycled'
                          ? 'muted'
                          : blocked
                            ? 'new'
                            : 'muted'
                  }>
                    {statusLabel}
                  </Badge>
                  {entry.pageUrl ? <Badge tone="muted">可打开原页面</Badge> : null}
                </div>

                <div className="mt-4 space-y-2 text-caption">
                  <div className="flex gap-2">
                    <span className="w-14 shrink-0 text-subtle">token</span>
                    <span className="min-w-0 break-all font-mono text-meta text-muted">{entry.token}</span>
                  </div>
                  {entry.pageUrl ? (
                    <div className="flex gap-2">
                      <span className="w-14 shrink-0 text-subtle">页面</span>
                      <a
                        href={entry.pageUrl}
                        target="_blank"
                        rel="noreferrer"
                        className="min-w-0 break-all text-primary hover:underline"
                      >
                        {entry.pageUrl}
                      </a>
                    </div>
                  ) : null}
                </div>

                <div className="mt-5 flex flex-wrap items-center gap-2">
                  <Button
                    size="sm"
                    disabled={busy || blocked}
                    onClick={() => void onIngest(entry)}
                  >
                    <Download className="mr-1.5 size-3.5" /> 入库并下载
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={busy || status === 'added' || status === 'downloaded' || status === 'downloading' || status === 'download_failed' || status === 'pending' || status === 'queued' || status === 'recycled' || status === 'deleted' || status === 'ignored'}
                    onClick={() => void onAddInbox(entry)}
                  >
                    <Inbox className="mr-1.5 size-3.5" /> {status === 'pending' || status === 'queued' ? '已在采集箱' : '仅加入采集箱'}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={busy || ['added', 'downloaded', 'downloading', 'recycled', 'deleted'].includes(status || '')}
                    onClick={() => void onIgnore(entry)}
                  >
                    <ShieldCheck className="mr-1.5 size-3.5" /> {status === 'ignored' ? '取消忽略' : '忽略'}
                  </Button>
                  {entry.pageUrl ? (
                    <Button size="sm" variant="outline" asChild>
                      <a href={entry.pageUrl} target="_blank" rel="noreferrer">
                        <ExternalLink className="mr-1.5 size-3.5" /> 打开原页面
                      </a>
                    </Button>
                  ) : null}
                  <Button size="sm" variant="ghost" onClick={onClose}>
                    <X className="mr-1.5 size-3.5" /> 关闭
                  </Button>
                </div>
                <div className="mt-3 text-meta text-subtle">
                  入库、加入采集箱或忽略后会跳到下一项；也可以直接按 ← / → 连续处理。
                </div>
              </div>
            </div>
          </div>
        ) : null}
      </DialogContent>
    </Dialog>
  )
}
