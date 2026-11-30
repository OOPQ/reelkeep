import * as React from 'react'

export type ColumnWidths = Record<string, number>

type Options = {
  min?: Record<string, number>
  max?: Record<string, number>
}

function loadWidths(key: string, defaults: ColumnWidths, options: Options): ColumnWidths {
  const out = { ...defaults }
  try {
    const parsed = JSON.parse(localStorage.getItem(key) || '{}') as Record<string, unknown>
    for (const name of Object.keys(defaults)) {
      const value = Number(parsed?.[name])
      if (!Number.isFinite(value)) continue
      const min = options.min?.[name] ?? 36
      const max = options.max?.[name] ?? 640
      out[name] = Math.max(min, Math.min(max, Math.round(value)))
    }
  } catch {
    // 读不到或格式不对时使用默认列宽。
  }
  return out
}

export function useResizableColumns(key: string, defaults: ColumnWidths, options: Options = {}) {
  const [widths, setWidths] = React.useState<ColumnWidths>(() => loadWidths(key, defaults, options))
  const [resizing, setResizing] = React.useState('')

  React.useEffect(() => {
    const timer = window.setTimeout(() => {
      try { localStorage.setItem(key, JSON.stringify(widths)) } catch { }
    }, 120)
    return () => window.clearTimeout(timer)
  }, [key, widths])

  const startResize = React.useCallback((column: string, event: React.PointerEvent<HTMLElement>) => {
    if (event.button !== 0) return
    event.preventDefault()
    event.stopPropagation()
    const startX = event.clientX
    const startWidth = widths[column] ?? defaults[column] ?? 100
    const min = options.min?.[column] ?? 36
    const max = options.max?.[column] ?? 640
    setResizing(column)
    document.body.style.userSelect = 'none'
    document.body.style.cursor = 'col-resize'

    const move = (e: PointerEvent) => {
      const next = Math.max(min, Math.min(max, Math.round(startWidth + e.clientX - startX)))
      setWidths(prev => ({ ...prev, [column]: next }))
    }
    const stop = () => {
      setResizing('')
      document.body.style.userSelect = ''
      document.body.style.cursor = ''
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', stop)
      window.removeEventListener('pointercancel', stop)
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', stop)
    window.addEventListener('pointercancel', stop)
  }, [defaults, options.max, options.min, widths])

  const reset = React.useCallback(() => setWidths({ ...defaults }), [defaults])
  const resetColumn = React.useCallback((column: string) => {
    setWidths(prev => ({ ...prev, [column]: defaults[column] ?? prev[column] }))
  }, [defaults])

  return { widths, resizing, startResize, reset, resetColumn }
}

export function ColumnResizeHandle({
  label,
  active,
  onResize,
  onReset,
}: {
  label: string
  active?: boolean
  onResize: (event: React.PointerEvent<HTMLElement>) => void
  onReset?: () => void
}) {
  return (
    <span
      role="separator"
      aria-orientation="vertical"
      aria-label={`调整${label}列宽`}
      title="拖拽调整列宽，双击恢复默认"
      onPointerDown={onResize}
      onDoubleClick={onReset}
      className="absolute -right-1 top-0 z-20 flex h-full w-2 cursor-col-resize touch-none items-center justify-center"
    >
      <span
        className={
          active
            ? 'h-full w-px bg-[color:var(--primary)]'
            : 'h-1/2 w-px bg-[color:var(--border)] transition-colors hover:bg-[color:var(--primary)]'
        }
      />
    </span>
  )
}
