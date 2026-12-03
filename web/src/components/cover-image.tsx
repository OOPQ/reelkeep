import * as React from 'react'
import { ImageOff } from 'lucide-react'
import type { CoverRef } from '@/types'
import { cn, coverUrl } from '@/lib/utils'
import { useUiStore } from '@/store/ui'

type CoverImageProps = {
  token: string
  cover?: CoverRef
  alt?: string
  className?: string
  imgClassName?: string
  full?: boolean
  fit?: 'cover' | 'contain'
  // backdrop 用同一张图做模糊底色，让 contain 留边不突兀；只给表格/固定缩略图用。
  backdrop?: boolean
  // 图片加载后回传自然宽高比，供画廊在 res 缺失时自适应布局。
  onAspect?: (aspect: number) => void
  eager?: boolean
}

export function CoverImage({
  token,
  cover,
  alt = '',
  className,
  imgClassName,
  full = false,
  fit = 'cover',
  backdrop = false,
  onAspect,
  eager = false,
}: CoverImageProps) {
  const coverRev = useUiStore(s => s.coverRev)
  const coverKey = cover?.uid || token
  const state = cover?.state || 'ready'
  const pending = state === 'queued' || state === 'fetching' || state === 'retry'
  const failed = state === 'failed' || state === 'unavailable'
  const src = !pending && !failed
    ? `${coverUrl(coverKey, full)}${cover?.version ? `&v=${encodeURIComponent(cover.version)}` : `&c=${coverRev}`}`
    : ''
  // 用 src 记录加载结果，而不是布尔值 + effect。否则切到下一条时，
  // 缓存的图片可能先触发 onLoad，随后 effect 把 loaded 重置为 false，骨架屏就永远不消失。
  const [loadedSrc, setLoadedSrc] = React.useState<string | null>(null)
  const [failedSrc, setFailedSrc] = React.useState<string | null>(null)
  const loaded = loadedSrc === src
  const failedLoad = failedSrc === src

  return (
    <div className={cn('relative overflow-hidden bg-surface-2', className)}>
      {!pending && !failed && !loaded && !failedLoad ? <div className="ui-skeleton absolute inset-0" /> : null}
      {pending ? (
        <div className="absolute inset-0 animate-pulse bg-surface-3/60" />
      ) : failed || failedLoad ? (
        <div className="absolute inset-0 grid place-items-center bg-[linear-gradient(135deg,var(--surface-3),var(--surface-2)_55%,var(--surface))] text-subtle">
          <ImageOff className="size-5 opacity-60" />
        </div>
      ) : (
        <>
          {backdrop ? (
            <img
              src={src}
              alt=""
              aria-hidden
              loading={eager ? 'eager' : 'lazy'}
              decoding="async"
              draggable={false}
              className="pointer-events-none absolute inset-0 h-full w-full scale-110 object-cover opacity-40 blur-xl"
            />
          ) : null}
          <img
            key={src}
            src={src}
            alt={alt}
            loading={eager ? 'eager' : 'lazy'}
            decoding="async"
            draggable={false}
            onLoad={e => {
              setLoadedSrc(src)
              const w = e.currentTarget.naturalWidth
              const h = e.currentTarget.naturalHeight
              if (onAspect && w >= 2 && h >= 2) onAspect(w / h)
            }}
            onError={() => setFailedSrc(src)}
            className={cn(
              'relative h-full w-full transition-opacity duration-200',
              fit === 'cover' ? 'object-cover' : 'object-contain',
              loaded ? 'opacity-100' : 'opacity-0',
              imgClassName,
            )}
          />
        </>
      )}
    </div>
  )
}
