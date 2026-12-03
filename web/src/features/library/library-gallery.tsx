import * as React from 'react'
import { Check, Download, Heart } from 'lucide-react'
import type { DownloadItem, MediaConfig, Row } from '@/types'
import { cn, rowTitle } from '@/lib/utils'
import { cardAspect } from '@/lib/gallery-layout'
import { buildJustifiedRows, JUSTIFIED_GAP } from '@/lib/justified-rows'
import { useUiStore } from '@/store/ui'
import { Card, CardBody, CardFooter, CardMedia, CardTitle } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { IconButton } from '@/components/ui/icon-button'
import { RatingInput } from '@/components/rating-input'
import { HoverPreview } from '@/components/hover-preview'
import { HoverCardOverlay } from '@/components/hover-card-overlay'
import { downloadButtonLabel, isDownloadBusy, DownloadProgress } from './download-status'
import { RowContextMenu, type RowMenuActions } from './row-context-menu'

type Props = {
  rows: Row[]
  downloads: Map<string, DownloadItem>
  media?: MediaConfig
  selected: string[]
  onToggle: (token: string) => void
  onOpen: (token: string, autoplay?: boolean) => void
  onFav: (row: Row) => void
  onRate: (row: Row, value: number) => void
  onDownload: (row: Row) => void
  menu: RowMenuActions
}

const TARGET_HEIGHT = { compact: 160, cozy: 200, large: 240 } as const
const MIN_WIDTH = { compact: 150, cozy: 182, large: 220 } as const
const MIN_CARD_WIDTH = { compact: 180, cozy: 210, large: 240 } as const
// 默认布局：宽松 5 条 / 标准 6 条 / 紧凑 7 条。
const GRID_COLUMNS = { compact: 7, cozy: 6, large: 5 } as const

type GalleryCardProps = {
  row: Row
  aspect: number
  mediaStyle: React.CSSProperties
  mediaFit?: 'cover' | 'contain'
  mediaBackdrop?: boolean
  stretch: boolean
  multi: boolean
  selected: string[]
  dl?: DownloadItem
  media?: MediaConfig
  onToggle: (token: string) => void
  onOpen: (token: string, autoplay?: boolean) => void
  onFav: (row: Row) => void
  onRate: (row: Row, value: number) => void
  onDownload: (row: Row) => void
  onAspect: (token: string, aspect: number) => void
  onHoverStart?: (row: Row, anchor: DOMRect, ctrlKey: boolean) => void
  onHoverEnd?: () => void
  menu: RowMenuActions
}

function GalleryCard({
  row, aspect, mediaStyle, mediaFit = 'cover', mediaBackdrop = false, stretch,
  multi, selected, dl, media, onToggle, onOpen, onFav, onRate, onDownload, onAspect,
  onHoverStart, onHoverEnd, menu,
}: GalleryCardProps) {
  const isSelected = selected.includes(row.token)
  return (
    <RowContextMenu row={row} actions={menu}>
      <Card
        className={cn(
          'group flex cursor-pointer flex-col overflow-hidden transition-[border-color,transform] hover:-translate-y-0.5 hover:border-border-strong',
          stretch && 'h-full',
          isSelected && 'border-primary',
        )}
        onClick={() => multi ? onToggle(row.token) : onOpen(row.token, true)}
        onMouseEnter={onHoverStart ? e => onHoverStart(row, e.currentTarget.getBoundingClientRect(), e.ctrlKey) : undefined}
        onMouseLeave={onHoverStart ? onHoverEnd : undefined}
      >
        <CardMedia
          data-cover-aspect={aspect.toFixed(3)}
          className="shrink-0"
          style={mediaStyle}
        >
          <HoverPreview
            token={row.token}
            cover={row.cover}
            preview={row.preview}
            media={media}
            full
            alt={rowTitle(row)}
            fit={mediaFit}
            backdrop={mediaBackdrop}
            className="absolute inset-0"
            onAspect={value => onAspect(row.token, value)}
          />

          {multi ? (
            <div className="absolute left-2 top-2 z-10" onClick={e => e.stopPropagation()}>
              <Checkbox
                aria-label={`选择 ${rowTitle(row)}`}
                checked={isSelected}
                onCheckedChange={() => onToggle(row.token)}
                className="size-[18px] border-white/70 bg-white/90 text-[#111] shadow-lg backdrop-blur data-[state=checked]:bg-primary data-[state=checked]:text-white"
              />
            </div>
          ) : null}

          <span className="absolute bottom-2 left-2 z-10 rounded-md border border-white/15 bg-black/55 px-2 py-0.5 text-body font-semibold text-white/90 backdrop-blur">
            {row.duration || '—'}
          </span>

          {dl && ['queued', 'downloading', 'paused'].includes(dl.state) ? (
            <div className="absolute inset-x-2 bottom-2 z-10 rounded-md border border-white/15 bg-black/60 px-2 py-1 backdrop-blur">
              <DownloadProgress item={dl} />
            </div>
          ) : null}
        </CardMedia>

        <CardBody className="flex-1 pb-2">
          <CardTitle className="text-caption">{row.title?.trim() || row.token}</CardTitle>
          {row.tags?.length ? (
            <div className="mt-1.5 flex min-w-0 items-center gap-1 overflow-hidden">
              {row.tags.slice(0, 2).map(tag => (
                <span
                  key={tag.id}
                  className="tag-chip inline-flex min-w-0 max-w-[64px] items-center gap-1 rounded-[5px] border px-1.5 py-[2px] text-meta leading-none"
                  style={{ '--tag-color': tag.color || 'var(--primary)' } as React.CSSProperties}
                  title={tag.name}
                >
                  <span className="size-1 shrink-0 rounded-full bg-current opacity-75" />
                  <span className="truncate">{tag.name}</span>
                </span>
              ))}
              {row.tags.length > 2 ? (
                <span className="shrink-0 rounded-[5px] border border-border bg-surface-2 px-1.5 py-[2px] text-meta leading-none text-subtle">
                  +{row.tags.length - 2}
                </span>
              ) : null}
            </div>
          ) : null}
        </CardBody>

        <CardFooter className="mt-auto gap-1 overflow-hidden px-2 py-1.5">
          <div className="min-w-0 shrink" onClick={e => e.stopPropagation()}>
            <RatingInput size="md" value={row.rating} onChange={value => onRate(row, value)} />
          </div>
          <div className="flex shrink-0 items-center gap-0.5" onClick={e => e.stopPropagation()}>
            {row.file_name ? (
              <IconButton label="打开文件位置" size="sm" className="text-success" onClick={() => menu.reveal(row)}>
                <Check className="size-3.5" />
              </IconButton>
            ) : (
              <IconButton
                label={downloadButtonLabel(row, dl)}
                size="sm"
                disabled={!!dl && isDownloadBusy(row, dl)}
                title={dl?.error || downloadButtonLabel(row, dl)}
                onClick={() => onDownload(row)}
              >
                <Download className="size-3.5" />
              </IconButton>
            )}
            <IconButton
              label={row.fav === '1' ? '取消收藏' : '收藏'}
              size="sm"
              className={cn(row.fav === '1' && 'text-danger')}
              onClick={() => onFav(row)}
            >
              <Heart className={cn('size-3.5', row.fav === '1' && 'fill-current')} />
            </IconButton>
          </div>
        </CardFooter>
      </Card>
    </RowContextMenu>
  )
}

type HoverState = {
  row: Row
  anchor: DOMRect
  aspect: number
}

export function LibraryGallery({ rows, downloads, media, selected, onToggle, onOpen, onFav, onRate, onDownload, menu }: Props) {
  const density = useUiStore(s => s.density)
  const galleryLayout = useUiStore(s => s.galleryLayout)
  const multi = useUiStore(s => s.multi)
  const targetHeight = TARGET_HEIGHT[density]
  const minWidth = MIN_WIDTH[density]
  const minCardWidth = MIN_CARD_WIDTH[density]

  const containerRef = React.useRef<HTMLDivElement>(null)
  const [containerWidth, setContainerWidth] = React.useState(0)
  React.useLayoutEffect(() => {
    const el = containerRef.current
    if (!el) return
    const update = () => setContainerWidth(el.clientWidth)
    update()
    if (typeof ResizeObserver === 'undefined') {
      window.addEventListener('resize', update)
      return () => window.removeEventListener('resize', update)
    }
    const observer = new ResizeObserver(update)
    observer.observe(el)
    return () => observer.disconnect()
  }, [])

  // 封面自然比例：res 为空时也能得到横/竖信息。按帧合并，避免整页加载触发大量重排。
  const [measured, setMeasured] = React.useState<Map<string, number>>(() => new Map())
  const pendingAspects = React.useRef(new Map<string, number>())
  const aspectFrame = React.useRef(0)
  const recordAspect = React.useCallback((token: string, aspect: number) => {
    if (!Number.isFinite(aspect) || aspect <= 0) return
    pendingAspects.current.set(token, aspect)
    if (aspectFrame.current) return
    aspectFrame.current = window.requestAnimationFrame(() => {
      aspectFrame.current = 0
      const batch = pendingAspects.current
      pendingAspects.current = new Map()
      setMeasured(prev => {
        let changed = false
        const next = new Map(prev)
        for (const [key, value] of batch) {
          const old = next.get(key)
          if (old === undefined || Math.abs(old - value) > 0.01) {
            next.set(key, value)
            changed = true
          }
        }
        return changed ? next : prev
      })
    })
  }, [])
  React.useEffect(() => () => {
    if (aspectFrame.current) window.cancelAnimationFrame(aspectFrame.current)
  }, [])

  const items = React.useMemo(
    () => rows.map(row => ({ row, aspect: cardAspect(row.res, measured.get(row.token)) })),
    [rows, measured],
  )
  const justified = React.useMemo(
    () => buildJustifiedRows(
      items.map(({ row, aspect }) => ({ key: row.token, aspect, data: row })),
      containerWidth,
      targetHeight,
      minCardWidth,
    ),
    [items, containerWidth, targetHeight, minCardWidth],
  )

  // 画廊悬浮展开层：按住 Ctrl 时显示，可在卡片间连续移动浏览。
  const [hover, setHover] = React.useState<HoverState | null>(null)
  const [hoverClosing, setHoverClosing] = React.useState(false)
  const hoverTarget = React.useRef<{ row: Row; anchor: DOMRect } | null>(null)
  const hoverRef = React.useRef<HoverState | null>(null)
  const ctrlHeld = React.useRef(false)
  const hoverTimer = React.useRef(0)
  React.useEffect(() => { hoverRef.current = hover }, [hover])
  const canHover = () => window.matchMedia('(hover: hover) and (pointer: fine)').matches
  const scheduleHover = (row: Row, anchor: DOMRect) => {
    if (multi || !canHover()) return
    window.clearTimeout(hoverTimer.current)
    // 浮层已经打开时，切到下一张卡立即更新，避免跨卡片浏览时闪断。
    const delay = hoverRef.current ? 0 : 160
    hoverTimer.current = window.setTimeout(() => {
      setHoverClosing(false)
      setHover({ row, anchor, aspect: cardAspect(row.res, measured.get(row.token)) })
    }, delay)
  }
  const handleHoverStart = (row: Row, anchor: DOMRect, ctrlKey: boolean) => {
    ctrlHeld.current = ctrlKey
    hoverTarget.current = { row, anchor }
    if (ctrlKey) scheduleHover(row, anchor)
  }
  const closeHover = (immediate = false) => {
    window.clearTimeout(hoverTimer.current)
    if (immediate) {
      setHover(null)
      setHoverClosing(false)
      return
    }
    setHoverClosing(true)
    hoverTimer.current = window.setTimeout(() => {
      setHover(null)
      setHoverClosing(false)
    }, 180)
  }
  const handleHoverEnd = () => {
    hoverTarget.current = null
    // Ctrl 仍按住时先不收起；等进入下一张卡立即切换，或离开画廊/松开 Ctrl 再收。
    if (!ctrlHeld.current) closeHover()
  }
  const handleGalleryLeave = () => {
    hoverTarget.current = null
    closeHover()
  }
  React.useEffect(() => () => window.clearTimeout(hoverTimer.current), [])
  React.useEffect(() => {
    const down = (e: KeyboardEvent) => {
      if (e.key !== 'Control') return
      ctrlHeld.current = true
      const target = hoverTarget.current
      if (target) scheduleHover(target.row, target.anchor)
    }
    const up = (e: KeyboardEvent) => {
      if (e.key !== 'Control') return
      ctrlHeld.current = false
      closeHover()
    }
    const blur = () => {
      ctrlHeld.current = false
      closeHover()
    }
    window.addEventListener('keydown', down)
    window.addEventListener('keyup', up)
    window.addEventListener('blur', blur)
    return () => {
      window.removeEventListener('keydown', down)
      window.removeEventListener('keyup', up)
      window.removeEventListener('blur', blur)
    }
  }, [galleryLayout, multi, measured])
  React.useEffect(() => {
    if (!hover) return
    const close = () => {
      setHover(null)
      setHoverClosing(false)
    }
    window.addEventListener('scroll', close, true)
    window.addEventListener('resize', close)
    return () => {
      window.removeEventListener('scroll', close, true)
      window.removeEventListener('resize', close)
    }
  }, [hover])
  React.useEffect(() => {
    hoverTarget.current = null
    setHover(null)
    setHoverClosing(false)
  }, [galleryLayout])
  React.useEffect(() => {
    if (!multi) return
    hoverTarget.current = null
    setHover(null)
    setHoverClosing(false)
  }, [multi])

  const renderCard = (
    row: Row,
    aspect: number,
    mediaStyle: React.CSSProperties,
    stretch: boolean,
    opts: { fit?: 'cover' | 'contain'; backdrop?: boolean; hover?: boolean } = {},
  ) => (
    <GalleryCard
      row={row}
      aspect={aspect}
      mediaStyle={mediaStyle}
      mediaFit={opts.fit}
      mediaBackdrop={opts.backdrop}
      stretch={stretch}
      multi={multi}
      selected={selected}
      dl={downloads.get(row.token)}
      media={media}
      onToggle={onToggle}
      onOpen={onOpen}
      onFav={onFav}
      onRate={onRate}
      onDownload={onDownload}
      onAspect={recordAspect}
      onHoverStart={opts.hover ? handleHoverStart : undefined}
      onHoverEnd={opts.hover ? handleHoverEnd : undefined}
      menu={menu}
    />
  )

  return (
    <>
      <div ref={containerRef} data-gallery-layout={galleryLayout} onMouseLeave={handleGalleryLeave}>
        {galleryLayout === 'masonry' ? (
          <div style={{ columnWidth: `${minWidth}px`, columnGap: JUSTIFIED_GAP, columnFill: 'balance' }}>
            {items.map(({ row, aspect }) => (
              <div key={row.token} className="mb-3 break-inside-avoid">
                {renderCard(row, aspect, { aspectRatio: String(aspect) }, false, { hover: true })}
              </div>
            ))}
          </div>
        ) : galleryLayout === 'grid' ? (
          <div
            className="grid gap-3"
            style={{ gridTemplateColumns: `repeat(${GRID_COLUMNS[density]},minmax(0,1fr))` }}
          >
            {items.map(({ row }) => (
              <div key={row.token} className="min-w-0">
                {renderCard(row, 16 / 9, { aspectRatio: '16 / 9' }, true, { hover: true })}
              </div>
            ))}
          </div>
        ) : (
          <div className="space-y-3">
            {justified.map((line, lineIndex) => (
              <div
                key={`${lineIndex}-${line.items[0]?.key || ''}`}
                data-justified-row
                className="flex items-stretch"
                style={{ gap: JUSTIFIED_GAP }}
              >
                {line.items.map(entry => (
                  <div
                    key={entry.key}
                    style={{
                      flexGrow: line.grow ? 1 : 0,
                      flexShrink: 0,
                      flexBasis: entry.baseWidth,
                      minWidth: entry.baseWidth,
                    }}
                  >
                    {renderCard(entry.data, entry.aspect, { height: targetHeight }, true, { fit: 'cover', hover: true })}
                  </div>
                ))}
              </div>
            ))}
          </div>
        )}
      </div>
      {hover ? (
        <HoverCardOverlay
          row={hover.row}
          anchor={hover.anchor}
          aspect={hover.aspect}
          closing={hoverClosing}
          media={media}
        />
      ) : null}
    </>
  )
}
