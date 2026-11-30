import * as React from 'react'
import type { Snapshot } from '@/types'
import { cn, formatTime } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent } from '@/components/ui/dialog'

export function TimelineDialog({
  open,
  onOpenChange,
  snapshots,
  onSeek,
  onDelete,
  onCover,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  snapshots: Snapshot[]
  onSeek: (time: number) => void
  onDelete: (name: string) => void
  onCover: (name: string) => void
}) {
  const ordered = React.useMemo(() => [...snapshots].sort((a, b) => a.time - b.time), [snapshots])
  const hasCover = ordered.some(s => s.isCover)
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        onOpenAutoFocus={e => e.preventDefault()}
        onFocus={e => { if (e.target === e.currentTarget) e.currentTarget.blur() }}
        title="播放时间轴"
        description={`${snapshots.length} 个进度快照 · 按时间串联`}
        className="w-[min(700px,calc(100vw-40px))]"
        footer={
          <div className="flex w-full items-center justify-between gap-2">
            <Button size="sm" variant="outline" onClick={() => onCover('')} disabled={!hasCover}>恢复默认封面</Button>
            <span className="hidden text-[9.5px] text-[color:var(--subtle)] sm:inline">快照保存在项目 data/snapshots</span>
            <Button size="sm" variant="outline" onClick={() => onOpenChange(false)}>关闭</Button>
          </div>
        }
      >
        <div className="max-h-[500px] overflow-auto p-4">
          {!ordered.length ? (
            <div className="py-12 text-center text-[11px] text-[color:var(--subtle)]">还没有快照，播放时点「快照」记录当前进度。</div>
          ) : (
            <div className="relative pl-8">
              <div className="absolute bottom-3 left-[11px] top-3 w-px bg-[color:var(--border-strong)]" />
              {ordered.map((s, index) => (
                <div key={s.name} className="relative pb-3 last:pb-0">
                  <span className={cn('absolute -left-8 top-3 grid size-6 place-items-center rounded-full border text-[9px] font-semibold', s.isCover ? 'border-[color:var(--danger)] bg-[color:var(--danger)] text-white' : 'border-[color:var(--border-strong)] bg-[color:var(--surface)] text-[color:var(--subtle)]')}>{index + 1}</span>
                  <div className={cn('rounded-lg border bg-[color:var(--surface-2)] p-2 transition-colors', s.isCover ? 'border-[color:color-mix(in_srgb,var(--danger)_45%,var(--border))]' : 'border-[color:var(--border)]')}>
                    <div className="flex items-center gap-2.5">
                      <img src={s.url} alt="" className="aspect-video w-[128px] shrink-0 rounded-md object-cover" loading="lazy" />
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-2">
                          <span className="font-mono text-[15px] font-semibold text-[color:var(--foreground)]">{formatTime(s.time)}</span>
                          {s.isCover ? <span className="rounded border border-[color:color-mix(in_srgb,var(--danger)_45%,var(--border))] px-1 py-0.5 text-[8px] text-[color:var(--danger)]">当前封面</span> : null}
                        </div>
                        <div className="mt-0.5 text-[9px] text-[color:var(--subtle)]">{s.createdAt}</div>
                      </div>
                      <div className="flex shrink-0 flex-col gap-1">
                        <Button size="sm" variant="outline" className="h-7" onClick={() => onSeek(s.time)}>跳转</Button>
                        <Button size="sm" variant="ghost" className="h-7" onClick={() => onCover(s.isCover ? '' : s.name)}>{s.isCover ? '默认封面' : '设为封面'}</Button>
                        <Button size="sm" variant="ghost" className="h-7 text-[color:var(--danger)]" onClick={() => onDelete(s.name)}>删除</Button>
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
