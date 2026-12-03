import { Camera, ChevronLeft, ChevronRight, CircleHelp, Download, List, Trash2 } from 'lucide-react'
import type { DownloadItem, Row } from '@/types'
import { Button } from '@/components/ui/button'
import { DialogClose } from '@/components/ui/dialog'
import { IconButton } from '@/components/ui/icon-button'
import { Tooltip } from '@/components/ui/tooltip'
import { DownloadProgress, downloadErrorText } from './download-status'

export function PreviewFooter({
  index,
  total,
  hasPrev,
  hasNext,
  longPressRate,
  canPlay,
  busySnap,
  pendingSnap,
  downloadItem,
  downloadBusy,
  downloadFailed,
  row,
  onPrev,
  onNext,
  onTimeline,
  onSnapshot,
  onDownload,
  onRemove,
}: {
  index: number
  total: number
  hasPrev: boolean
  hasNext: boolean
  longPressRate: number
  canPlay: boolean
  busySnap: boolean
  pendingSnap: boolean
  downloadItem?: DownloadItem
  downloadBusy: boolean
  downloadFailed: boolean
  row: Row
  onPrev: () => void
  onNext: () => void
  onTimeline: () => void
  onSnapshot: () => void
  onDownload: () => void
  onRemove: () => void
}) {
  return (
    <div className="flex w-full items-center justify-between gap-3">
      <Tooltip
        content={
          <span>
            空格 播放/暂停 · 长按 {longPressRate}× · ←→ 5s · ↑↓ 音量 · F 全屏 · M 静音 · Del 移入回收站
          </span>
        }
      >
        <span tabIndex={0} role="button" aria-label="播放器快捷键" className="hidden cursor-help text-subtle hover:text-foreground md:inline">
          <CircleHelp className="size-4" />
        </span>
      </Tooltip>
      <div className="ml-auto flex items-center gap-1.5">
        <div className="mr-1 flex items-center gap-0.5">
          <IconButton label="上一项" size="sm" onClick={onPrev} disabled={!hasPrev}>
            <ChevronLeft className="size-3.5" />
          </IconButton>
          <span className="min-w-[40px] text-center text-meta tabular-nums text-subtle">{index + 1}/{total}</span>
          <IconButton label="下一项" size="sm" onClick={onNext} disabled={!hasNext}>
            <ChevronRight className="size-3.5" />
          </IconButton>
        </div>
        <Button size="sm" variant="outline" onClick={onTimeline}>
          <List className="size-3.5" /> 时间轴
        </Button>
        <Button size="sm" variant="outline" onClick={onSnapshot} disabled={!canPlay || busySnap || pendingSnap}>
          <Camera className="size-3.5" /> {busySnap ? '保存中…' : pendingSnap ? '生成中…' : '快照'}
        </Button>
        {!row.file_name && downloadItem ? (
          downloadBusy ? (
            <div className="w-28 rounded-md border border-border bg-surface-2 px-2 py-1">
              <DownloadProgress item={downloadItem} />
            </div>
          ) : downloadFailed ? (
            <Button
              size="sm"
              variant="outline"
              onClick={onDownload}
              title={downloadItem.error || '下载失败'}
              className="max-w-[240px] border-danger-soft-border text-danger"
            >
              <Download className="size-3.5 shrink-0" />
              <span className="truncate">下载失败 · {downloadErrorText(downloadItem)}</span>
            </Button>
          ) : null
        ) : null}
        <Button size="sm" variant="outline" onClick={onRemove} title="移入回收站，可在提示中撤销">
          <Trash2 className="size-3.5" /> 移入回收站
        </Button>
        <DialogClose asChild>
          <Button size="sm" variant="ghost">关闭</Button>
        </DialogClose>
      </div>
    </div>
  )
}
