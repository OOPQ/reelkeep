import * as React from 'react'
import { BarChart3 } from 'lucide-react'
import { chartCoverFallback } from './chart-utils'

export function CoverThumb({ url, title, token, pageUrl }: { url?: string; title?: string; token?: string; pageUrl?: string }) {
  const resolved = url || chartCoverFallback(token, pageUrl)
  const [bad, setBad] = React.useState(false)
  React.useEffect(() => setBad(false), [resolved])
  if (!resolved || bad) {
    return (
      <div className="flex aspect-video w-full items-center justify-center rounded bg-[color:var(--surface-2)] text-[color:var(--subtle)]">
        <BarChart3 className="size-4" />
      </div>
    )
  }
  return (
    <img
      src={resolved}
      alt={title || ''}
      loading="lazy"
      referrerPolicy="no-referrer"
      onError={() => setBad(true)}
      className="aspect-video w-full rounded object-cover"
    />
  )
}
