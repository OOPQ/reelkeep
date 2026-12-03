import * as React from 'react'
import { CheckCircle2, ChevronLeft, ChevronRight, ExternalLink, RefreshCw, ShieldCheck, Trash2 as TrashIcon } from 'lucide-react'
import type { LinkCandidate } from '@/types'
import { formatBytes } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { CoverImage } from '@/components/cover-image'
import { INBOX_STATUS_LABEL, inboxStatusTone } from './inbox-status'

export function InboxDetailDialog({
  items,
  item,
  busy,
  onClose,
  onSelect,
  onApply,
  onResolve,
  onStatus,
  onDelete,
}: {
  items: LinkCandidate[]
  item: LinkCandidate | null
  busy: string
  onClose: () => void
  onSelect: (id: number) => void
  onApply: (item: LinkCandidate) => Promise<void>
  onResolve: (item: LinkCandidate) => Promise<void>
  onStatus: (ids: number[], status: LinkCandidate['status']) => Promise<void>
  onDelete: (ids: number[]) => Promise<void>
}) {
  const index = item ? items.findIndex(i => i.id === item.id) : -1
  const prev = index > 0 ? items[index - 1] : null
  const next = index >= 0 && index < items.length - 1 ? items[index + 1] : null

  React.useEffect(() => {
    if (!item) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'ArrowLeft' && prev) onSelect(prev.id)
      if (e.key === 'ArrowRight' && next) onSelect(next.id)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [item, prev, next, onSelect])

  const deleteAndMove = async () => {
    if (!item) return
    const fallback = next || prev
    await onDelete([item.id])
    if (fallback) onSelect(fallback.id)
    else onClose()
  }

  return (
    <Dialog open={!!item} onOpenChange={open => { if (!open) onClose() }}>
      <DialogContent
        title={item?.title || '采集箱详情'}
        description={item ? `${item.source || '未知来源'}${item.chartKey ? ` · ${item.chartKey}` : ''}` : undefined}
        size="lg"
      >
        {item ? (
          <div className="space-y-4 p-4">
            <div className="flex flex-wrap items-center gap-2">
              <Button size="sm" variant="outline" disabled={!prev} onClick={() => prev && onSelect(prev.id)}>
                <ChevronLeft className="size-3.5" /> 上一项
              </Button>
              <span className="text-meta tabular-nums text-subtle">
                {index + 1} / {items.length}
              </span>
              <Button size="sm" variant="outline" disabled={!next} onClick={() => next && onSelect(next.id)}>
                下一项 <ChevronRight className="size-3.5" />
              </Button>
              <span className="ml-auto text-meta text-subtle">← / → 切换</span>
            </div>

            <div className="grid gap-4 sm:grid-cols-[320px_1fr]">
              <div className="overflow-hidden rounded-xl border border-border bg-surface-2">
                {item.coverUrl ? (
                  <img src={item.coverUrl} alt={item.title || ''} className="aspect-video w-full bg-surface-2 object-contain" />
                ) : item.token ? (
                  <CoverImage token={item.token} cover={item.cover} full alt={item.title || item.token} fit="contain" backdrop className="aspect-video w-full" />
                ) : (
                  <div className="grid aspect-video place-items-center text-meta text-subtle">暂无封面</div>
                )}
                <div className="border-t border-border p-3 text-meta text-muted">
                  <div className="flex items-center justify-between">
                    <span>状态</span>
                    <Badge tone={inboxStatusTone(item.status)}>{INBOX_STATUS_LABEL[item.status]}</Badge>
                  </div>
                  <div className="mt-2 flex items-center justify-between">
                    <span>可入库</span>
                    <span className={item.hasRow ? 'text-success' : 'text-subtle'}>{item.hasRow ? '是' : '否'}</span>
                  </div>
                  {item.status === 'added' ? (
                    <div className="mt-2 flex items-center justify-between">
                      <span>下载</span>
                      <span className={item.fileState === 'present' ? 'text-success' : item.downloadState === 'failed' ? 'text-danger' : 'text-muted'}>
                        {item.fileState === 'present' ? '已下载' : item.downloadState === 'failed' ? '下载失败' : item.downloadState === 'queued' || item.downloadState === 'downloading' ? '下载中' : '无文件'}
                      </span>
                    </div>
                  ) : null}
                </div>
              </div>

              <div className="min-w-0">
                <div className="text-title-sm font-semibold leading-snug">{item.title || item.url || item.pageUrl || `#${item.id}`}</div>
                <div className="mt-1 flex flex-wrap gap-1.5">
                  <Badge tone="muted">{item.kind === 'chart' ? '榜单' : item.kind === 'list' ? '列表' : '链接'}</Badge>
                  {item.batchName ? <Badge tone="muted">{item.batchName}</Badge> : null}
                  {item.error ? <Badge tone="bad">有错误</Badge> : null}
                </div>

                <dl className="mt-4 grid gap-2 text-caption">
                  <Field label="来源" value={item.source || '—'} />
                  <Field label="榜单" value={item.chartKey || item.chartId || '—'} />
                  <Field label="页面" value={item.pageUrl || item.url || '—'} href={item.pageUrl || item.url} />
                  {item.mediaUrl ? <Field label="直链" value={item.mediaUrl} href={item.mediaUrl} mono /> : null}
                  {item.size ? <Field label="大小" value={formatBytes(item.size)} /> : null}
                  {item.contentType ? <Field label="类型" value={item.contentType.split(';')[0]} /> : null}
                  {item.probeError ? <Field label="检测" value={item.probeError} error /> : null}
                  {item.error ? <Field label="错误" value={item.error} error /> : null}
                </dl>

                <div className="mt-5 flex flex-wrap items-center gap-2">
                  {item.status === 'pending' && item.hasRow ? (
                    <Button size="sm" disabled={busy === 'apply'} onClick={() => void onApply(item)}>
                      <CheckCircle2 className="mr-1.5 size-3.5" /> 入库并下载
                    </Button>
                  ) : null}
                  {(!item.hasRow || item.status === 'failed') ? (
                    <Button size="sm" variant="outline" disabled={busy === `resolve-${item.id}`} onClick={() => void onResolve(item)}>
                      <RefreshCw className={busy === `resolve-${item.id}` ? 'size-3.5 animate-spin' : 'size-3.5'} /> 解析
                    </Button>
                  ) : null}
                  <Button size="sm" variant="outline" disabled={busy === 'status'} onClick={() => void onStatus([item.id], item.status === 'ignored' ? 'pending' : 'ignored')}>
                    <ShieldCheck className="size-3.5" /> {item.status === 'ignored' ? '恢复待确认' : '忽略'}
                  </Button>
                  <Button size="sm" variant="danger" disabled={busy === 'delete'} onClick={() => void deleteAndMove()}>
                    <TrashIcon className="size-3.5" /> 删除
                  </Button>
                  {item.pageUrl ? (
                    <Button size="sm" variant="ghost" asChild>
                      <a href={item.pageUrl} target="_blank" rel="noreferrer"><ExternalLink className="size-3.5" /> 原页面</a>
                    </Button>
                  ) : null}
                </div>
              </div>
            </div>
          </div>
        ) : null}
      </DialogContent>
    </Dialog>
  )
}

function Field({ label, value, href, mono, error }: { label: string; value: string; href?: string; mono?: boolean; error?: boolean }) {
  return (
    <div className="grid grid-cols-[48px_1fr] gap-2">
      <dt className="text-subtle">{label}</dt>
      <dd className={`min-w-0 break-all ${mono ? 'font-mono text-meta' : ''} ${error ? 'text-danger' : 'text-muted'}`}>
        {href ? <a href={href} target="_blank" rel="noreferrer" className="text-primary hover:underline">{value}</a> : value}
      </dd>
    </div>
  )
}
