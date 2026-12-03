import * as React from 'react'
import { createPortal } from 'react-dom'
import type { MediaConfig, Row } from '@/types'
import { HoverPreview } from '@/components/hover-preview'
import { rowTitle } from '@/lib/utils'

type Props = {
  row: Row
  anchor: DOMRect
  aspect: number
  closing: boolean
  media?: MediaConfig
}

/**
 * 画廊悬浮展开层：
 * - 固定定位 + portal，脱离画廊布局，不挤压其它卡片；
 * - 有视频/preview 时播放视频，否则保留封面；
 * - 指针穿透，按住 Ctrl 在卡片间移动时持续更新；
 * - 按封面实际比例展示；从锚点位置缩放展开/收起。
 */
export function HoverCardOverlay({ row, anchor, aspect, closing, media }: Props) {
  const [open, setOpen] = React.useState(false)
  React.useEffect(() => {
    if (closing) {
      setOpen(false)
      return
    }
    const id = window.requestAnimationFrame(() => setOpen(true))
    return () => window.cancelAnimationFrame(id)
  }, [closing])

  const viewportW = window.innerWidth
  const viewportH = window.innerHeight
  const maxW = Math.min(520, Math.max(200, viewportW - 24))
  const maxH = Math.min(480, Math.max(200, viewportH - 24))
  const ratio = Number.isFinite(aspect) && aspect > 0 ? aspect : 16 / 9

  let width = Math.min(maxW, Math.max(240, anchor.width * 1.5))
  let height = width / ratio
  if (height > maxH) {
    height = maxH
    width = height * ratio
  }
  if (width > maxW) {
    width = maxW
    height = width / ratio
  }

  const left = Math.max(12, Math.min(viewportW - width - 12, anchor.left + anchor.width / 2 - width / 2))
  let top = anchor.top - height - 12
  if (top < 12) top = anchor.bottom + 12
  top = Math.max(12, Math.min(viewportH - height - 12, top))
  const originX = Math.max(0, Math.min(width, anchor.left + anchor.width / 2 - left))
  const originY = anchor.top >= top ? 0 : height

  return createPortal(
    <div
      data-hover-overlay
      aria-hidden
      className="fixed overflow-hidden rounded-xl border border-border-strong bg-surface shadow-[0_24px_64px_rgba(0,0,0,.45)]"
      style={{
        left,
        top,
        width,
        height,
        zIndex: 80,
        opacity: open && !closing ? 1 : 0,
        transform: `scale(${open && !closing ? 1 : 0.96})`,
        transformOrigin: `${originX}px ${originY}px`,
        transition: 'opacity 180ms ease, transform 180ms ease, left 160ms ease, top 160ms ease, width 160ms ease, height 160ms ease',
        pointerEvents: 'none',
      }}
    >
      <HoverPreview
        key={row.token}
        token={row.token}
        cover={row.cover}
        preview={row.preview}
        media={media}
        full
        alt={rowTitle(row)}
        active
        fit="cover"
        className="pointer-events-none absolute inset-0"
      />
      <div className="pointer-events-none absolute inset-x-0 bottom-0 z-20 bg-[linear-gradient(180deg,transparent,rgba(0,0,0,.78))] px-3 pb-2.5 pt-10 text-white">
        <div className="line-clamp-2 text-body font-semibold leading-4">{rowTitle(row)}</div>
        <div className="mt-1 flex items-center gap-2 text-meta text-white/70">
          <span>{row.duration || '—'}</span>
          <span>·</span>
          <span>{row.res || '未知分辨率'}</span>
          {row.source || row.site ? <><span>·</span><span className="truncate">{row.source || row.site}</span></> : null}
        </div>
      </div>
    </div>,
    document.body,
  )
}
