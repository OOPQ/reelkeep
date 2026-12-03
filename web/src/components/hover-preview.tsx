import * as React from 'react'
import type { CoverRef, MediaConfig, PreviewRef } from '@/types'
import { cn, mediaUrl, previewUrl } from '@/lib/utils'
import { post } from '@/lib/api'
import { CoverImage } from '@/components/cover-image'

const PREVIEW_ENABLED_KEY = 'pektino.preview.enabled'

function previewEnabled() {
  try {
    return localStorage.getItem(PREVIEW_ENABLED_KEY) !== '0'
  } catch {
    return true
  }
}

export function HoverPreview({
  token,
  cover,
  preview,
  media,
  alt = '',
  className,
  full = false,
  fit = 'cover',
  backdrop = false,
  onAspect,
  active = false,
}: {
  token: string
  cover?: CoverRef
  preview?: PreviewRef
  media?: MediaConfig
  alt?: string
  className?: string
  full?: boolean
  fit?: 'cover' | 'contain'
  backdrop?: boolean
  onAspect?: (aspect: number) => void
  // active 用于悬浮展开层：挂载即启动，不依赖鼠标再次进入。
  active?: boolean
}) {
  const [gifVersion, setGifVersion] = React.useState('')
  const [previewFormat, setPreviewFormat] = React.useState<'mp4' | 'gif'>('mp4')
  const [visible, setVisible] = React.useState(false)
  const [hovering, setHovering] = React.useState(false)
  const [fallbackActive, setFallbackActive] = React.useState(false)
  const rootRef = React.useRef<HTMLDivElement>(null)
  const videoRef = React.useRef<HTMLVideoElement>(null)
  const fallbackRef = React.useRef<HTMLVideoElement>(null)
  const poll = React.useRef(0)
  const mounted = React.useRef(true)

  React.useEffect(() => {
    mounted.current = true
    return () => {
      mounted.current = false
      window.clearInterval(poll.current)
    }
  }, [])

  React.useEffect(() => {
    if (!preview || preview.state === 'unavailable' || !previewEnabled()) return
    if (preview.state === 'ready' && preview.version) {
      setPreviewFormat(preview.format === 'gif' ? 'gif' : 'mp4')
      setGifVersion(preview.version)
      setFallbackActive(false)
    }
  }, [preview?.state, preview?.version, preview?.format])

  React.useEffect(() => {
    if (!preview || preview.state === 'unavailable' || !previewEnabled()) return
    const t = window.setTimeout(() => { void ensure() }, 600)
    return () => window.clearTimeout(t)
  }, [preview?.state, token])

  async function ensure() {
    if (!preview || preview.state === 'unavailable' || !previewEnabled()) return
    if (preview.state === 'ready' && preview.version) {
      setGifVersion(preview.version)
      return
    }
    try {
      const r = await post<{ ok: boolean; state?: string; version?: string; format?: string }>('/api/preview/ensure', { token })
      if (!mounted.current) return
      if (r.ok && r.state === 'ready' && r.version) {
        setPreviewFormat(r.format === 'gif' ? 'gif' : 'mp4')
        setGifVersion(r.version)
        setFallbackActive(false)
        return
      }
      if (!r.ok) return
      window.clearInterval(poll.current)
      poll.current = window.setInterval(async () => {
        try {
          const res = await fetch(`/api/preview/status?token=${encodeURIComponent(token)}`, { cache: 'no-store' })
          const data = await res.json() as { ok?: boolean; preview?: PreviewRef }
          if (!mounted.current || !data.ok || data.preview?.state !== 'ready' || !data.preview.version) return
          window.clearInterval(poll.current)
          setPreviewFormat(data.preview.format === 'gif' ? 'gif' : 'mp4')
          setGifVersion(data.preview.version)
        } catch { }
      }, 1200)
    } catch { }
  }

  React.useEffect(() => {
    if (!active) return
    setVisible(true)
    setHovering(true)
    if (!gifVersion) setFallbackActive(Boolean(media))
    void ensure()
  }, [active])

  // Warm the preview for cards that are actually near the viewport. This makes
  // the first hover feel instant without generating for the whole library.
  React.useEffect(() => {
    if (!rootRef.current || !preview || preview.state === 'unavailable' || !previewEnabled()) return
    const el = rootRef.current
    const io = new IntersectionObserver(entries => {
      if (!entries.some(e => e.isIntersecting)) return
      setVisible(true)
      void ensure()
      io.disconnect()
    }, { rootMargin: '160px' })
    io.observe(el)
    return () => io.disconnect()
  }, [preview?.state, preview?.version, token])

  React.useEffect(() => {
    const v = videoRef.current
    if (!v) return
    if (hovering && visible) {
      v.currentTime = 0
      void v.play().catch(() => {})
    } else {
      v.pause()
      v.currentTime = 0
    }
  }, [hovering, visible, gifVersion, previewFormat])

  React.useEffect(() => {
    const v = fallbackRef.current
    if (!v) return
    if (fallbackActive && hovering) void v.play().catch(() => {})
    else {
      v.pause()
      v.currentTime = 0
    }
  }, [fallbackActive, hovering])

  const stopPolling = () => window.clearInterval(poll.current)

  return (
    <div
      ref={rootRef}
      data-preview-state={preview?.state || 'none'}
      data-preview-visible={visible ? '1' : '0'}
      className={cn('group relative overflow-hidden', className)}
      onMouseEnter={() => { setVisible(true); setHovering(true); if (!gifVersion) setFallbackActive(Boolean(media)); void ensure() }}
      onFocus={() => { setVisible(true); setHovering(true); if (!gifVersion) setFallbackActive(Boolean(media)); void ensure() }}
      onMouseLeave={() => { setHovering(false); setFallbackActive(false); stopPolling() }}
      onBlur={() => { setHovering(false); setFallbackActive(false); stopPolling() }}
    >
      <CoverImage token={token} cover={cover} full={full} alt={alt} fit={fit} backdrop={backdrop} onAspect={onAspect} className="h-full w-full" />
      {fallbackActive && !gifVersion && media ? (
        <video
          ref={fallbackRef}
          src={mediaUrl(media.base, media.key, token, 0)}
          muted
          loop
          playsInline
          preload="metadata"
          className="pointer-events-none absolute inset-0 z-10 h-full w-full object-cover"
          onLoadedMetadata={e => {
            if (e.currentTarget.duration > 2) e.currentTarget.currentTime = e.currentTarget.duration * 0.3
            void e.currentTarget.play().catch(() => {})
          }}
          onError={() => setFallbackActive(false)}
        />
      ) : null}
      {gifVersion && visible ? (
        previewFormat === 'mp4' ? (
          <video
            ref={videoRef}
            src={previewUrl(token, gifVersion)}
            muted
            loop
            playsInline
            preload="metadata"
            className="pointer-events-none absolute inset-0 z-10 h-full w-full object-cover opacity-0 transition-opacity duration-200 group-hover:opacity-100"
            onError={() => setPreviewFormat('gif')}
          />
        ) : (
          <img
            src={previewUrl(token, gifVersion)}
            alt={`${alt} 动态预览`}
            className="pointer-events-none absolute inset-0 z-10 h-full w-full object-cover opacity-0 transition-opacity duration-200 group-hover:opacity-100"
            draggable={false}
            onError={() => setGifVersion('')}
          />
        )
      ) : null}
    </div>
  )
}
