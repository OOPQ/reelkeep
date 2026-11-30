import * as React from 'react'
import { ChevronLeft, ChevronRight, ExternalLink, Inbox, X } from 'lucide-react'
import type { ChartEntry } from './types'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent } from '@/components/ui/dialog'

export function ChartEntryDetailDialog({
  entries,
  index,
  chartName,
  inboxStatus,
  busy,
  onClose,
  onIndexChange,
  onAddInbox,
}: {
  entries: ChartEntry[]
  index: number
  chartName?: string
  inboxStatus: Record<string, string>
  busy?: boolean
  onClose: () => void
  onIndexChange: (index: number) => void
  onAddInbox: (entry: ChartEntry) => Promise<void>
}) {
  const entry = index >= 0 && index < entries.length ? entries[index] : null
  const prev = index > 0 ? entries[index - 1] : null
  const next = index >= 0 && index < entries.length - 1 ? entries[index + 1] : null
  const status = entry ? inboxStatus[entry.token] : undefined
  const statusLabel = status === 'added'
    ? '已入库'
    : status === 'pending' || status === 'queued'
      ? '已加入待入库'
      : status === 'failed'
        ? '上次失败'
        : status === 'ignored'
          ? '已忽略'
          : status === 'recycled'
            ? '回收站'
            : status === 'deleted'
              ? '已删除'
              : '未入库'
  const blocked = status === 'added' || status === 'pending' || status === 'queued' || status === 'recycled' || status === 'deleted'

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
        className="w-[min(940px,calc(100vw-32px))]"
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
              <span className="text-[10px] tabular-nums text-[color:var(--subtle)]">
                {index + 1} / {entries.length}
              </span>
              <Button
                size="sm"
                variant="outline"
                disabled={!next}
                onClick={() => next && onIndexChange(index + 1)}
              >
                下一项 <ChevronRight className="size-3.5" />
              </Button>
              <span className="ml-auto text-[9px] text-[color:var(--subtle)]">← / → 切换</span>
            </div>

            <div className="grid gap-4 sm:grid-cols-[360px_1fr]">
              <div className="overflow-hidden rounded-xl border border-[color:var(--border)] bg-[color:var(--surface-2)]">
                {entry.coverUrl ? (
                  <img
                    src={entry.coverUrl}
                    alt={entry.title || ''}
                    loading="lazy"
                    referrerPolicy="no-referrer"
                    className="aspect-video w-full object-cover"
                  />
                ) : (
                  <div className="grid aspect-video place-items-center text-[10px] text-[color:var(--subtle)]">
                    暂无封面
                  </div>
                )}
                <div className="flex items-center justify-between border-t border-[color:var(--border)] px-3 py-2 text-[10px] text-[color:var(--subtle)]">
                  <span>排名 #{entry.rank}</span>
                  <span>{entry.score ? Math.round(entry.score).toLocaleString() : '—'}</span>
                </div>
              </div>

              <div className="min-w-0">
                <div className="text-[16px] font-semibold leading-snug">{entry.title || entry.token}</div>
                <div className="mt-2 flex flex-wrap gap-1.5">
                  <Badge tone={
                    status === 'added'
                      ? 'ok'
                      : status === 'deleted' || status === 'failed'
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

                <div className="mt-4 space-y-2 text-[11px]">
                  <div className="flex gap-2">
                    <span className="w-14 shrink-0 text-[color:var(--subtle)]">token</span>
                    <span className="min-w-0 break-all font-mono text-[10px] text-[color:var(--muted)]">{entry.token}</span>
                  </div>
                  {entry.pageUrl ? (
                    <div className="flex gap-2">
                      <span className="w-14 shrink-0 text-[color:var(--subtle)]">页面</span>
                      <a
                        href={entry.pageUrl}
                        target="_blank"
                        rel="noreferrer"
                        className="min-w-0 break-all text-[color:var(--primary-2)] hover:underline"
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
                    onClick={() => void onAddInbox(entry)}
                  >
                    <Inbox className="mr-1.5 size-3.5" /> {statusLabel === '未入库' || statusLabel === '上次失败' || statusLabel === '已忽略' ? '加入待入库' : statusLabel}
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
                <div className="mt-3 text-[9.5px] text-[color:var(--subtle)]">
                  加入待入库后可继续解析、编辑并确认入库。
                </div>
              </div>
            </div>
          </div>
        ) : null}
      </DialogContent>
    </Dialog>
  )
}
