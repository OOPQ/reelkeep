import * as React from 'react'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { cn } from '@/lib/utils'

type TagItem = { key: string | number; label: React.ReactNode }

/**
 * 单行标签；放不下的显示 +N，悬浮查看全部。
 * 测量用隐藏副本，避免只靠固定数量导致长标签溢出。
 */
export function OverflowTags({ items, className }: { items: TagItem[]; className?: string }) {
  const containerRef = React.useRef<HTMLDivElement>(null)
  const measureRef = React.useRef<HTMLDivElement>(null)
  const [visibleCount, setVisibleCount] = React.useState(items.length)
  const signature = items.map(item => String(item.label)).join('|')

  React.useLayoutEffect(() => {
    const container = containerRef.current
    const measure = measureRef.current
    if (!container || !measure) return

    const update = () => {
      const width = container.getBoundingClientRect().width
      const children = Array.from(measure.children) as HTMLElement[]
      const widths = children.map(child => child.getBoundingClientRect().width)
      const gap = 4
      const moreWidth = 34
      let used = 0
      let count = 0
      for (let i = 0; i < widths.length; i++) {
        const next = used + (i ? gap : 0) + widths[i]
        const reserve = i < widths.length - 1 ? moreWidth + gap : 0
        if (next + reserve > width) break
        used = next
        count = i + 1
      }
      setVisibleCount(count)
    }

    update()
    const observer = new ResizeObserver(update)
    observer.observe(container)
    return () => observer.disconnect()
  }, [signature])

  if (!items.length) return null
  const hidden = items.slice(visibleCount)

  return (
    <div ref={containerRef} className={cn('relative flex min-w-0 items-center gap-1 overflow-hidden', className)}>
      <div
        ref={measureRef}
        aria-hidden
        className="pointer-events-none absolute left-0 top-0 flex gap-1 whitespace-nowrap opacity-0"
      >
        {items.map(item => (
          <span key={item.key} className="rounded-full border border-border bg-surface-2 px-2 py-0.5 text-meta">
            {item.label}
          </span>
        ))}
      </div>

      {items.slice(0, visibleCount).map(item => (
        <span key={item.key} className="shrink-0 whitespace-nowrap rounded-full border border-border bg-surface-2 px-2 py-0.5 text-meta text-muted">
          {item.label}
        </span>
      ))}

      {hidden.length ? (
        <Popover>
          <PopoverTrigger asChild>
            <button
              type="button"
              className="shrink-0 rounded-full border border-border bg-surface-3 px-2 py-0.5 text-meta text-subtle hover:text-foreground"
              aria-label={`还有 ${hidden.length} 个标签`}
            >
              +{hidden.length}
            </button>
          </PopoverTrigger>
          <PopoverContent align="end" className="max-w-[320px] p-2">
            <div className="flex flex-wrap gap-1">
              {hidden.map(item => (
                <span key={item.key} className="rounded-full border border-border bg-surface-2 px-2 py-0.5 text-meta text-muted">
                  {item.label}
                </span>
              ))}
            </div>
          </PopoverContent>
        </Popover>
      ) : null}
    </div>
  )
}
