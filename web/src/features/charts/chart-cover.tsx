import * as React from 'react'
import { BarChart3 } from 'lucide-react'
import { chartCoverFallback } from './chart-utils'

export function CoverThumb({ url, title, token, pageUrl }: { url?: string; title?: string; token?: string; pageUrl?: string }) {
  const resolved = url || chartCoverFallback(token, pageUrl)
  const [bad, setBad] = React.useState(false)
  React.useEffect(() => setBad(false), [resolved])
  if (!resolved || bad) {
    return (
      <div className="flex aspect-video w-full items-center justify-center rounded bg-surface-2 text-subtle">
        <BarChart3 className="size-4" />
      </div>
    )
  }
  return (
    <div className="relative aspect-video w-full overflow-hidden rounded bg-surface-2">
      <img
        src={resolved}
        alt=""
        aria-hidden
        loading="lazy"
        referrerPolicy="no-referrer"
        draggable={false}
        className="pointer-events-none absolute inset-0 h-full w-full scale-110 object-cover opacity-40 blur-xl"
      />
      <img
        src={resolved}
        alt={title || ''}
        loading="lazy"
        referrerPolicy="no-referrer"
        onError={() => setBad(true)}
        className="relative h-full w-full object-contain"
      />
    </div>
  )
}
